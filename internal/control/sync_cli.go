package control

import (
	"flag"
	"fmt"
	"net/http"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
)

func (c *cliContext) cmdSync(args []string) int {
	const usage = `用法:
  studioctl sync status
  studioctl sync scope [--accounts=true|false] [--credentials=true|false] [--proxy=true|false] [--browser=true|false]
                       [--browser-profiles=true|false] [--password-book=true|false] [--password-secrets=true|false] [--byok=true|false]
  studioctl sync target [--backend local|webdav|s3|github|gitee] [--preset P] [--name N] [--local-path DIR]
                        [--endpoint URL] [--bucket B] [--region R] [--repo owner/repo] [--branch B] [--prefix P]
                        [--username U] [--secret-env ENV] [--passphrase-env ENV] [--network direct|follow_studio]
                        [--encryption encrypted|none] [--webdav-compat=true|false] [--test] [--test-only] [--confirm]
  studioctl sync preview
  studioctl sync run [--byok-conflict use_remote|use_local] [--browser-conflict use_remote|use_local] [--book-password-env ENV] --confirm
  studioctl sync export --output PATH [--accounts=true|false] [--credentials=true|false] [--proxy=true|false] [--browser=true|false]
                        [--browser-profiles=true|false] [--password-book=true|false] [--password-secrets=true|false] [--byok=true|false]
                        [--encrypted=true|false] [--use-vault] [--passphrase-env ENV] [--book-password-env ENV] [--confirm]
  studioctl sync inspect --file PATH [--use-vault] [--passphrase-env ENV] [--book-password-env ENV]
  studioctl sync import --file PATH [--accounts=true|false] [--credentials=true|false] [--proxy=true|false] [--browser=true|false]
                        [--browser-profiles=true|false] [--password-book=true|false] [--password-secrets=true|false] [--byok=true|false]
                        [--apply-tombstones] [--use-vault] [--passphrase-env ENV] [--book-password-env ENV] --confirm`
	if len(args) == 0 || isHelpToken(args[0]) {
		fmt.Fprintln(c.stdout, usage)
		return 0
	}
	switch strings.ToLower(strings.TrimSpace(args[0])) {
	case "status":
		return c.callAndEmit(http.MethodGet, wire.PathSync, nil)
	case "preview":
		return postAndEmit(c, wire.PathMaintenance, wire.MaintenanceRequest{PreviewSync: true})
	case "scope":
		return c.cmdSyncScope(args[1:], usage)
	case "target":
		return c.cmdSyncTarget(args[1:], usage)
	case "export":
		return c.cmdSyncExport(args[1:], usage)
	case "inspect":
		return c.cmdSyncInspect(args[1:], usage)
	case "import":
		return c.cmdSyncImport(args[1:], usage)
	case "run":
		fs := newQuietFlagSet("sync run")
		byokRes := fs.String("byok-conflict", "", "use_remote | use_local")
		browserRes := fs.String("browser-conflict", "", "use_remote | use_local")
		bookPassEnv := fs.String("book-password-env", "", "")
		confirm := fs.Bool("confirm", false, "确认执行双向同步")
		if err := fs.Parse(args[1:]); err != nil || fs.NArg() != 0 {
			return c.emitArgError(usage)
		}
		var bookMaster string
		if err := fillCLISyncEnvSecrets("", *bookPassEnv, nil, &bookMaster); err != nil {
			return c.emitArgError(err.Error())
		}
		return postAndEmit(c, wire.PathSyncExecute, wire.SyncExecuteRequest{
			BYOKConflictResolution: *byokRes, BrowserConflictResolution: *browserRes,
			PasswordBookMaster: bookMaster, Confirm: *confirm,
		})
	default:
		return c.emitArgError(usage)
	}
}

func (c *cliContext) cmdSyncScope(args []string, usage string) int {
	fs := newQuietFlagSet("sync scope")
	acc := fs.Bool("accounts", false, "")
	creds := fs.Bool("credentials", true, "")
	byok := fs.Bool("byok", false, "")
	proxy := fs.Bool("proxy", false, "")
	browser := fs.Bool("browser", false, "")
	browserProfiles := fs.Bool("browser-profiles", false, "")
	pb := fs.Bool("password-book", false, "")
	pbSecrets := fs.Bool("password-secrets", true, "")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return c.emitArgError(usage)
	}
	var req wire.SyncScopeRequest
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "accounts":
			req.Accounts = acc
		case "credentials":
			req.IncludeAccountCredentials = creds
		case "byok":
			req.BYOK = byok
		case "proxy":
			req.IncludeAccountProxy = proxy
		case "browser":
			req.IncludeAccountBrowser = browser
		case "browser-profiles":
			req.BrowserProfiles = browserProfiles
		case "password-book":
			req.PasswordBook = pb
		case "password-secrets":
			req.IncludePasswordSecrets = pbSecrets
		}
	})
	return postAndEmit(c, wire.PathSyncScope, req)
}

func (c *cliContext) cmdSyncTarget(args []string, usage string) int {
	fs := newQuietFlagSet("sync target")
	req := wire.SyncTargetRequest{}
	fs.StringVar(&req.Backend, "backend", "", "")
	fs.StringVar(&req.Preset, "preset", "", "")
	fs.StringVar(&req.DisplayName, "name", "", "")
	fs.StringVar(&req.LocalPath, "local-path", "", "")
	fs.StringVar(&req.Endpoint, "endpoint", "", "")
	fs.StringVar(&req.Bucket, "bucket", "", "")
	fs.StringVar(&req.Region, "region", "", "")
	fs.StringVar(&req.Repo, "repo", "", "")
	fs.StringVar(&req.Branch, "branch", "", "")
	fs.StringVar(&req.Prefix, "prefix", "", "")
	fs.StringVar(&req.Username, "username", "", "")
	fs.StringVar(&req.NetworkMode, "network", "", "")
	fs.StringVar(&req.EncryptionMode, "encryption", "", "")
	secretEnv := fs.String("secret-env", "", "")
	passEnv := fs.String("passphrase-env", "", "")
	pathStyle := fs.Bool("path-style", false, "")
	webdavCompat := fs.Bool("webdav-compat", false, "")
	fs.BoolVar(&req.TestConnection, "test", false, "")
	fs.BoolVar(&req.TestOnly, "test-only", false, "")
	fs.BoolVar(&req.ChangePassphrase, "change-passphrase", false, "")
	fs.BoolVar(&req.Confirm, "confirm", false, "")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return c.emitArgError(usage)
	}
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "path-style":
			req.PathStyle = pathStyle
		case "webdav-compat":
			req.WebDAVCompatibility = webdavCompat
		}
	})
	if *secretEnv != "" {
		val, err := proxyPassword(*secretEnv, false, nil)
		if err != nil {
			return c.emitArgError(err.Error())
		}
		req.Secret = val
	}
	if *passEnv != "" {
		val, err := proxyPassword(*passEnv, false, nil)
		if err != nil {
			return c.emitArgError(err.Error())
		}
		req.Passphrase = val
	}
	return postAndEmit(c, wire.PathSyncTarget, req)
}

func (c *cliContext) cmdSyncExport(args []string, usage string) int {
	fs := newQuietFlagSet("sync export")
	req := wire.SyncArchiveExportRequest{}
	fs.StringVar(&req.FilePath, "output", "", "")
	acc := fs.Bool("accounts", false, "")
	creds := fs.Bool("credentials", true, "")
	proxy := fs.Bool("proxy", false, "")
	browser := fs.Bool("browser", false, "")
	browserProfiles := fs.Bool("browser-profiles", false, "")
	pb := fs.Bool("password-book", false, "")
	pbSecrets := fs.Bool("password-secrets", true, "")
	byok := fs.Bool("byok", false, "")
	enc := fs.Bool("encrypted", true, "")
	fs.BoolVar(&req.UseVaultPassphrase, "use-vault", false, "")
	passEnv := fs.String("passphrase-env", "", "")
	bookPassEnv := fs.String("book-password-env", "", "")
	fs.BoolVar(&req.Confirm, "confirm", false, "")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return c.emitArgError(usage)
	}
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "accounts":
			req.Accounts = acc
		case "credentials":
			req.IncludeAccountCredentials = creds
		case "proxy":
			req.IncludeAccountProxy = proxy
		case "browser":
			req.IncludeAccountBrowser = browser
		case "browser-profiles":
			req.BrowserProfiles = browserProfiles
		case "password-book":
			req.PasswordBook = pb
		case "password-secrets":
			req.IncludePasswordSecrets = pbSecrets
		case "byok":
			req.BYOK = byok
		case "encrypted":
			req.Encrypted = enc
		}
	})
	if err := fillCLISyncEnvSecrets(*passEnv, *bookPassEnv, &req.Passphrase, &req.PasswordBookMaster); err != nil {
		return c.emitArgError(err.Error())
	}
	return postAndEmit(c, wire.PathSyncExport, req)
}

func (c *cliContext) cmdSyncInspect(args []string, usage string) int {
	fs := newQuietFlagSet("sync inspect")
	req := wire.SyncArchiveInspectRequest{}
	fs.StringVar(&req.FilePath, "file", "", "")
	fs.BoolVar(&req.UseVaultPassphrase, "use-vault", false, "")
	passEnv := fs.String("passphrase-env", "", "")
	bookPassEnv := fs.String("book-password-env", "", "")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return c.emitArgError(usage)
	}
	if err := fillCLISyncEnvSecrets(*passEnv, *bookPassEnv, &req.Passphrase, &req.PasswordBookMaster); err != nil {
		return c.emitArgError(err.Error())
	}
	return postAndEmit(c, wire.PathSyncInspect, req)
}

func (c *cliContext) cmdSyncImport(args []string, usage string) int {
	fs := newQuietFlagSet("sync import")
	req := wire.SyncArchiveImportRequest{}
	fs.StringVar(&req.FilePath, "file", "", "")
	fs.BoolVar(&req.UseVaultPassphrase, "use-vault", false, "")
	acc := fs.Bool("accounts", false, "")
	creds := fs.Bool("credentials", true, "")
	fs.BoolVar(&req.IncludeAccountProxy, "proxy", false, "")
	fs.BoolVar(&req.IncludeAccountBrowser, "browser", false, "")
	browserProfiles := fs.Bool("browser-profiles", false, "")
	pb := fs.Bool("password-book", false, "")
	pbSecrets := fs.Bool("password-secrets", true, "")
	byok := fs.Bool("byok", false, "")
	fs.BoolVar(&req.ApplyTombstones, "apply-tombstones", false, "")
	passEnv := fs.String("passphrase-env", "", "")
	bookPassEnv := fs.String("book-password-env", "", "")
	fs.BoolVar(&req.Confirm, "confirm", false, "")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return c.emitArgError(usage)
	}
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "accounts":
			req.ImportAccounts = acc
		case "credentials":
			req.IncludeAccountCredentials = creds
		case "browser-profiles":
			req.ImportBrowserBundle = browserProfiles
		case "password-book":
			req.ImportPasswordBook = pb
		case "password-secrets":
			req.IncludePasswordSecrets = pbSecrets
		case "byok":
			req.ImportBYOK = byok
		}
	})
	if err := fillCLISyncEnvSecrets(*passEnv, *bookPassEnv, &req.Passphrase, &req.PasswordBookMaster); err != nil {
		return c.emitArgError(err.Error())
	}
	return postAndEmit(c, wire.PathSyncImport, req)
}

func fillCLISyncEnvSecrets(passEnv, bookPassEnv string, passphrase, bookMaster *string) error {
	if passEnv != "" && passphrase != nil {
		val, err := proxyPassword(passEnv, false, nil)
		if err != nil {
			return err
		}
		*passphrase = val
	}
	if bookPassEnv != "" && bookMaster != nil {
		val, err := proxyPassword(bookPassEnv, false, nil)
		if err != nil {
			return err
		}
		*bookMaster = val
	}
	return nil
}
