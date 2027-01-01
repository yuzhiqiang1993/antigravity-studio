package guide

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

// 只对确认时列出的目标执行操作。空 ID 列表在服务端代表全部，不能拿来表示不安装。
type change struct {
	enable          *bool
	rotate          bool
	cli             bool
	skills          []model.LocalControlSkillTarget
	uninstallSkills []model.LocalControlSkillTarget
}

func installable(status string) bool    { return status == "missing" || status == "outdated" }
func removableSkill(status string) bool { return status == "current" || status == "outdated" }

func autoTarget(t model.LocalControlSkillTarget) bool {
	return (t.Detected || t.ID == "agents") && installable(t.Status)
}

func outdatedAssets(info model.LocalControlInfo) change {
	op := change{cli: info.CLIStatus == "outdated"}
	for _, t := range info.SkillTargets {
		if t.Status == "outdated" && strings.TrimSpace(t.ID) != "" {
			op.skills = append(op.skills, t)
		}
	}
	return op
}

func coreSetup(info model.LocalControlInfo) (change, string, string) {
	op := change{cli: installable(info.CLIStatus)}
	if !info.Enabled || !info.Running {
		op.enable = new(true)
		if op.cli {
			return op, "welcomeSetupNeedAll", "welcomeSetupBtn"
		}
		return op, "welcomeSetupNeedControl", "welcomeEnableBtn"
	}
	if info.CLIStatus == "outdated" {
		return op, "welcomeSetupNeedRepair", "welcomeRepairBtn"
	}
	if op.cli {
		return op, "welcomeSetupNeedCli", "welcomeSetupBtn"
	}
	switch info.CLIStatus {
	case "current":
		return op, "welcomeReadyStatus", ""
	case "custom", "blocked":
		return op, "welcomeCliProtected", ""
	}
	return op, "welcomeSafeNote", ""
}

func (op change) verified(info model.LocalControlInfo) bool {
	if op.enable != nil && (info.Enabled != *op.enable || info.Running != *op.enable) {
		return false
	}
	if (op.rotate && !info.Running) || (op.cli && info.CLIStatus != "current") {
		return false
	}
	for _, expected := range op.skills {
		if !slices.ContainsFunc(info.SkillTargets, func(t model.LocalControlSkillTarget) bool {
			return t.ID == expected.ID && t.Status == "current"
		}) {
			return false
		}
	}
	for _, removed := range op.uninstallSkills {
		if !slices.ContainsFunc(info.SkillTargets, func(t model.LocalControlSkillTarget) bool {
			return t.ID == removed.ID && t.Status == "missing"
		}) {
			return false
		}
	}
	return true
}

func (op change) apply(ctx context.Context, svc *service.StudioService, verifyErr error) error {
	if op.enable != nil {
		info, err := svc.SetLocalControlEnabled(*op.enable)
		if err != nil {
			return err
		}
		if info.Enabled != *op.enable || info.Running != *op.enable {
			return verifyErr
		}
	}
	if op.rotate {
		_, err := svc.RotateLocalControlToken()
		return err
	}
	if op.cli && ctx.Err() == nil {
		if _, err := svc.InstallLocalControlCLI(); err != nil {
			return err
		}
	}
	if len(op.skills) > 0 && ctx.Err() == nil {
		ids := make([]string, 0, len(op.skills))
		for _, t := range op.skills {
			if !installable(t.Status) || strings.TrimSpace(t.ID) == "" {
				return verifyErr
			}
			ids = append(ids, t.ID)
		}
		if _, err := svc.InstallLocalControlSkills(ids); err != nil {
			return err
		}
	}
	if len(op.uninstallSkills) > 0 && ctx.Err() == nil {
		ids := make([]string, 0, len(op.uninstallSkills))
		for _, t := range op.uninstallSkills {
			if !removableSkill(t.Status) || strings.TrimSpace(t.ID) == "" {
				return verifyErr
			}
			ids = append(ids, t.ID)
		}
		if _, err := svc.UninstallLocalControlSkills(ids); err != nil {
			return err
		}
	}
	return ctx.Err()
}

func (g *guide) request(op change, title, detail string) {
	if len(op.skills) != 0 {
		names := make([]string, 0, len(op.skills))
		for _, t := range op.skills {
			names = append(names, t.Name)
		}
		detail += "\n" + g.T(skillsLabel(op.skills)) + " · " + strings.Join(names, ", ")
	}
	if len(op.uninstallSkills) != 0 {
		names := make([]string, 0, len(op.uninstallSkills))
		for _, t := range op.uninstallSkills {
			names = append(names, t.Name)
		}
		detail += "\n" + g.T("hostThemeUninstall") + " · " + strings.Join(names, ", ")
	}
	g.Confirm(title, strings.TrimSpace(detail), func() { g.run(op, false) })
}

func (g *guide) run(op change, silent bool) {
	if g.busy() {
		return
	}
	g.failure.Set("")
	g.pending = op
	svc, ctx, private := g.Svc, g.Ctx, g.Private
	verifyErr := errors.New(g.T("welcomeVerifyFailed"))
	permissionErr := errors.New(g.T("hostThemeMarkSaveFailed"))
	window := ui.Current()
	var next model.LocalControlInfo
	g.Do(writeKey, func() error {
		err := op.apply(ctx, svc, verifyErr)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// 启动监听前配置可能已保存，批量安装也可能部分成功，失败时同样回读。
		next = svc.GetLocalControlInfo()
		if err == nil && !op.verified(next) {
			err = verifyErr
		}
		if err == nil {
			return nil
		}
		if errors.Is(err, fs.ErrPermission) {
			err = permissionErr
		} else if private {
			err = verifyErr
		}
		window.Post(func() {
			if ctx.Err() == nil {
				g.info.Set(&next)
				g.failure.Set(g.T("welcomeAiActionFailed", "error", err.Error()))
			}
		})
		return err
	}, func() {
		for _, t := range op.uninstallSkills {
			g.choices[t.ID] = false
		}
		g.info.Set(&next)
		if silent {
			return
		}
		switch {
		case !op.cli && op.enable == nil && len(op.uninstallSkills) > 0:
			g.Toast(g.T("welcomeSkillsUninstalled"))
		case !op.cli && op.enable == nil && len(op.skills) > 0:
			g.Toast(g.T("welcomeSkillsSynced"))
		case next.Enabled && next.Running && next.CLIStatus == "current" && !op.rotate:
			g.Toast(g.T("welcomeSetupSuccess"))
		case op.rotate:
			g.Toast(g.T("commonReset") + " Token · " + g.T("sessionsSubagentStatusDone"))
		case op.cli:
			g.Toast("studioctl · " + g.T("hostThemeInstalledBadge"))
		default:
			g.Toast(g.T("settingsConfigSaved"))
		}
	})
}
