// Package elevate 负责"需要管理员权限的那一半工作"：写任务文件、以管理员身份
// 重启自身、等待结果、读回结果。
//
// 为什么不用命令行传参：版本根目录含空格且可能含中文，拼进命令行容易出现转义
// 事故；改成传一个任务文件路径，内容和编码都由我们自己控制。
package elevate

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"GoSwitch/internal/config"
	"GoSwitch/internal/winapi"
)

// FlagApplyMachine 是子进程的识别开关。
const FlagApplyMachine = "--apply-machine"

// jobTTL 之后的任务文件视为过期，拒绝执行。
const jobTTL = 5 * time.Minute

// Job 描述一次提权写入。
type Job struct {
	Nonce      string `json:"nonce"`
	Root       string `json:"root"`
	Goroot     string `json:"goroot"`
	ManagedBin string `json:"managed_bin"`
	CreatedMS  int64  `json:"created_ms"`
}

// Result 是子进程写回的执行结果。
type Result struct {
	Nonce  string   `json:"nonce"`
	OK     bool     `json:"ok"`
	Error  string   `json:"error"`
	Detail []string `json:"detail"`
}

// Paths 是一次提权会话的落盘位置。
type Paths struct {
	Job    string
	Result string
}

// NewJob 生成带随机 nonce 的任务。
func NewJob(root, goroot, managedBin string) (Job, error) {
	nonce, err := randomNonce()
	if err != nil {
		return Job{}, err
	}
	return Job{
		Nonce:      nonce,
		Root:       filepath.Clean(root),
		Goroot:     filepath.Clean(goroot),
		ManagedBin: filepath.Clean(managedBin),
		CreatedMS:  time.Now().UnixMilli(),
	}, nil
}

func randomNonce() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("生成随机标识失败：%w", err)
	}
	return hex.EncodeToString(buf), nil
}

// Write 把任务写到 tmp 目录，返回任务与结果文件路径。
func Write(j Job) (Paths, error) {
	tmp, err := config.TmpDir()
	if err != nil {
		return Paths{}, err
	}
	paths := Paths{
		Job:    filepath.Join(tmp, "job-"+j.Nonce+".json"),
		Result: filepath.Join(tmp, "result-"+j.Nonce+".json"),
	}

	data, err := json.MarshalIndent(j, "", "  ")
	if err != nil {
		return Paths{}, fmt.Errorf("序列化任务失败：%w", err)
	}
	if err := os.WriteFile(paths.Job, data, 0o600); err != nil {
		return Paths{}, fmt.Errorf("写入任务文件失败：%w", err)
	}
	_ = os.Remove(paths.Result)
	return paths, nil
}

// ReadJob 读取并校验任务文件。
//
// 校验项：路径存在且在 tmp 目录内、未过期、goroot 必须位于 root 之下。
// 这是防止提权进程被当成"任意目录写入"跳板的关键。
func ReadJob(jobPath string) (Job, error) {
	tmp, err := config.TmpDir()
	if err != nil {
		return Job{}, err
	}

	abs, err := filepath.Abs(jobPath)
	if err != nil {
		return Job{}, err
	}
	if !strings.EqualFold(filepath.Dir(abs), strings.TrimSuffix(tmp, `\`)) {
		return Job{}, fmt.Errorf("任务文件不在临时目录内，已拒绝执行：%s", abs)
	}
	if !strings.HasPrefix(filepath.Base(abs), "job-") || filepath.Ext(abs) != ".json" {
		return Job{}, fmt.Errorf("任务文件名不合法：%s", abs)
	}

	data, err := os.ReadFile(abs)
	if err != nil {
		return Job{}, fmt.Errorf("读取任务文件失败：%w", err)
	}

	var j Job
	if err := json.Unmarshal(data, &j); err != nil {
		return Job{}, fmt.Errorf("任务文件格式错误：%w", err)
	}

	if j.Nonce == "" || !strings.Contains(filepath.Base(abs), j.Nonce) {
		return Job{}, errors.New("任务标识与文件名不匹配")
	}
	if age := time.Since(time.UnixMilli(j.CreatedMS)); age > jobTTL || age < -time.Minute {
		return Job{}, fmt.Errorf("任务已过期（%s），请重新操作", age.Truncate(time.Second))
	}
	if !filepath.IsAbs(j.Root) || !filepath.IsAbs(j.Goroot) || !filepath.IsAbs(j.ManagedBin) {
		return Job{}, errors.New("任务路径必须为绝对路径")
	}
	if !isUnder(j.Goroot, j.Root) {
		return Job{}, fmt.Errorf("任务目标 %s 不在版本根目录 %s 之内", j.Goroot, j.Root)
	}
	return j, nil
}

// WriteResult 由提权子进程调用，写回执行结果。
func WriteResult(paths Paths, r Result) error {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	tmp := paths.Result + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("写入结果文件失败：%w", err)
	}
	return os.Rename(tmp, paths.Result)
}

// ReadResult 由父进程调用，读取子进程结果。
func ReadResult(paths Paths, nonce string) (Result, error) {
	data, err := os.ReadFile(paths.Result)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Result{}, errors.New("提权进程没有留下结果，可能被系统终止")
		}
		return Result{}, fmt.Errorf("读取结果文件失败：%w", err)
	}

	var r Result
	if err := json.Unmarshal(data, &r); err != nil {
		return Result{}, fmt.Errorf("结果文件格式错误：%w", err)
	}
	if r.Nonce != nonce {
		return Result{}, errors.New("结果文件的标识与本次任务不匹配")
	}
	return r, nil
}

// Cleanup 删除本次任务的两个文件，忽略错误。
func Cleanup(paths Paths) {
	_ = os.Remove(paths.Job)
	_ = os.Remove(paths.Result)
	_ = os.Remove(paths.Result + ".tmp")
}

// Launch 以管理员权限重启自身执行任务，并等待其结束。
func Launch(paths Paths) (int, error) {
	exe, err := os.Executable()
	if err != nil {
		return 0, fmt.Errorf("无法定位自身程序：%w", err)
	}
	params := FlagApplyMachine + ` "` + paths.Job + `"`
	return winapi.RunAsElevated(exe, params)
}

// isUnder 判断 child 是否位于 parent 目录之内。
func isUnder(child, parent string) bool {
	rel, err := filepath.Rel(filepath.Clean(parent), filepath.Clean(child))
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, `..\`) && !filepath.IsAbs(rel)
}
