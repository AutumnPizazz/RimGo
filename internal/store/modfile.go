package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// ModDisableTarget 是要切换物理禁用状态的模组目录。
type ModDisableTarget struct {
	Path      string
	PackageID string
}

// ModDisableRequest 是批量物理禁用/解除请求。
type ModDisableRequest struct {
	Disabled                bool
	Targets                 []ModDisableTarget
	ConfirmProcessUncertain bool
	Process                 *ProcessDetector
}

// ModDisableResult 是单个模组的操作结果。
// 路径冲突或文件系统错误只影响当前项，不阻止同批其他模组。
type ModDisableResult struct {
	Path      string `json:"path"`
	PackageID string `json:"packageId,omitempty"`
	OK        bool   `json:"ok"`
	Changed   bool   `json:"changed,omitempty"`
	Error     string `json:"error,omitempty"`
}

// ModDisableOutcome 是批量操作结果。
type ModDisableOutcome struct {
	Disabled         bool               `json:"disabled"`
	Results          []ModDisableResult `json:"results"`
	Success          int                `json:"success"`
	Failed           int                `json:"failed"`
	ProcessUncertain bool               `json:"processUncertain,omitempty"`
}

// SetModsDisabled 通过重命名 About.xml / About.xml.disabled 切换模组的物理禁用状态。
// 与 ModsConfig.xml 写入共用进程内互斥锁，并在前一步检查游戏是否在运行。
func SetModsDisabled(req ModDisableRequest) (*ModDisableOutcome, error) {
	WriteMu.Lock()
	defer WriteMu.Unlock()

	out := &ModDisableOutcome{Disabled: req.Disabled, Results: make([]ModDisableResult, 0, len(req.Targets))}

	proc := CheckGameProcess(req.Process)
	if proc.Running {
		return out, ErrGameRunning
	}
	if proc.Uncertain && !req.ConfirmProcessUncertain {
		return out, needConfirm(ConfirmProcessUncertain, proc.Detail)
	}
	out.ProcessUncertain = proc.Uncertain

	for _, target := range req.Targets {
		res := ModDisableResult{Path: target.Path, PackageID: target.PackageID}
		if target.Path == "" {
			res.Error = "缺少模组目录路径"
			out.Failed++
			out.Results = append(out.Results, res)
			continue
		}
		changed, err := setModAboutDisabled(target.Path, req.Disabled)
		if err != nil {
			res.Error = err.Error()
			out.Failed++
		} else {
			res.OK = true
			res.Changed = changed
			out.Success++
		}
		out.Results = append(out.Results, res)
	}
	return out, nil
}

// setModAboutDisabled 在当前模组目录内原子改名 About.xml。
// 不覆盖已存在的目标文件；两个文件同时存在时返回冲突让用户处理。
func setModAboutDisabled(modPath string, disabled bool) (bool, error) {
	aboutDir := filepath.Join(modPath, "About")
	activePath := filepath.Join(aboutDir, "About.xml")
	disabledPath := activePath + ".disabled"

	hasActive, err := regularFileState(activePath)
	if err != nil {
		return false, fmt.Errorf("检查 About.xml 失败: %w", err)
	}
	hasDisabled, err := regularFileState(disabledPath)
	if err != nil {
		return false, fmt.Errorf("检查 About.xml.disabled 失败: %w", err)
	}
	if hasActive && hasDisabled {
		return false, errors.New("About.xml 与 About.xml.disabled 同时存在，请先手动处理冲突")
	}

	if disabled {
		if !hasActive {
			if hasDisabled {
				return false, nil
			}
			return false, errors.New("找不到 About.xml，无法物理禁用")
		}
		if err := os.Rename(activePath, disabledPath); err != nil {
			return false, fmt.Errorf("重命名 About.xml 为 About.xml.disabled 失败: %w", err)
		}
		syncDir(aboutDir)
		return true, nil
	}

	if !hasDisabled {
		if hasActive {
			return false, nil
		}
		return false, errors.New("找不到 About.xml.disabled，无法解除物理禁用")
	}
	if err := os.Rename(disabledPath, activePath); err != nil {
		return false, fmt.Errorf("重命名 About.xml.disabled 为 About.xml 失败: %w", err)
	}
	syncDir(aboutDir)
	return true, nil
}

func regularFileState(path string) (bool, error) {
	st, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	if !st.Mode().IsRegular() {
		return false, fmt.Errorf("%s 不是普通文件", path)
	}
	return true, nil
}
