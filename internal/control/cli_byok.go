package control

import (
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (c *cliContext) cmdBYOK(args []string) int {
	if len(args) == 0 || isHelpToken(args[0]) {
		fmt.Fprintln(c.stdout, "用法: studioctl byok <presets|list|fetch|add|model|test|toggle|remove> [参数]")
		return 0
	}
	sub := strings.ToLower(args[0])
	rest := args[1:]
	switch sub {
	case "presets":
		return c.callAndEmit(http.MethodGet, wire.PathBYOKPresets, nil)
	case "list":
		return c.callAndEmit(http.MethodGet, wire.PathBYOKProviders, nil)
	case "fetch":
		if len(rest) != 1 || strings.TrimSpace(rest[0]) == "" {
			return c.emitArgError("用法: studioctl byok fetch <provider_id>")
		}
		return postAndEmit(c, wire.PathBYOKFetch, wire.FetchProviderRequest{ProviderID: rest[0]})
	case "add", "upsert":
		return c.cmdBYOKAdd(rest)
	case "model":
		return c.cmdBYOKModel(rest)
	case "test":
		return c.cmdBYOKTest(rest)
	case "toggle":
		if len(rest) == 0 {
			return c.emitArgError("用法: studioctl byok toggle <binding_id>")
		}
		return postAndEmit(c, wire.PathBYOKToggle, wire.ToggleBindingRequest{BindingID: rest[0]})
	case "remove", "delete":
		return c.cmdBYOKRemove(rest)
	default:
		return c.emitArgError(fmt.Sprintf("未知 byok 子命令 %q", sub))
	}
}

func (c *cliContext) cmdBYOKAdd(args []string) int {
	fs := newQuietFlagSet("byok add")
	providerID := fs.String("id", "", "可选：更新指定 provider_id")
	preset := fs.String("preset", "", "内置预设 ID（先运行 studioctl byok presets 查看）")
	name := fs.String("name", "", "服务商显示名称")
	protocol := fs.String("protocol", "", "协议 (openai_chat_completions|openai_responses|anthropic_messages|gemini_generate_content)")
	baseURL := fs.String("base-url", "", "服务商接口基地址")
	modelsEP := fs.String("models-endpoint", "", "可选：自定义模型列表端点")
	generateEP := fs.String("generate-endpoint", "", "可选：自定义生成请求端点")
	connTimeout := fs.Int64("connect-timeout-ms", 0, "连接超时毫秒")
	reqTimeout := fs.Int64("request-timeout-ms", 0, "请求超时毫秒")
	idleTimeout := fs.Int64("stream-idle-timeout-ms", 0, "流式空闲超时毫秒")
	maxRetries := fs.Int("max-retries", -1, "最大重试次数 (0~5)")
	sendPromptCacheKey := fs.Bool("send-prompt-cache-key", false, "向 OpenAI 兼容服务商发送会话缓存键")
	enable := fs.Bool("enable", false, "启用该服务商")
	disable := fs.Bool("disable", false, "停用该服务商")
	apiKey := fs.String("api-key", "", "API Key 明文（推荐优先用 --api-key-env 或 --api-key-stdin）")
	apiKeyEnv := fs.String("api-key-env", "", "从指定环境变量名读取 API Key")
	apiKeyStdin := fs.Bool("api-key-stdin", false, "从标准输入读取 API Key")
	credFile := fs.String("credentials-file", "", "Vertex AI 服务账号 JSON 文件路径")
	clearCredFile := fs.Bool("clear-credentials-file", false, "清除已保存的 Vertex AI 服务账号凭据文件路径")
	gcpProject := fs.String("gcp-project", "", "Vertex AI GCP Project ID")
	gcpLocation := fs.String("gcp-location", "", "Vertex AI Location（如 global / us-central1）")
	modelsCSV := fs.String("models", "", "逗号分隔的模型 ID 列表（例如 deepseek-chat,deepseek-reasoner）")
	autoFetch := fs.Bool("auto-fetch", false, "自动从上游拉取模型列表并绑定")
	limit := fs.Int("limit", 5, "--auto-fetch 最多自动绑定的模型数 (1~20)")
	filter := fs.String("filter", "", "--auto-fetch 模型名过滤关键词")
	replaceModels := fs.Bool("replace-models", false, "替换而非追加该服务商已有模型")
	runTest := fs.Bool("test", false, "保存后自动测试连通性")
	if err := fs.Parse(args); err != nil {
		return c.emitFlagError(err)
	}

	resolvedKey, err := resolveCLIAPIKey(*apiKey, *apiKeyEnv, *apiKeyStdin, c.stdin)
	if err != nil {
		return c.emitArgError(err.Error())
	}

	var modelInputs []model.ControlBYOKModelInput
	for raw := range strings.SplitSeq(*modelsCSV, ",") {
		if id := strings.TrimSpace(raw); id != "" {
			modelInputs = append(modelInputs, model.ControlBYOKModelInput{ID: id})
		}
	}

	req := model.ControlBYOKUpsertRequest{
		ProviderID:           strings.TrimSpace(*providerID),
		PresetID:             strings.TrimSpace(*preset),
		Name:                 strings.TrimSpace(*name),
		Protocol:             strings.TrimSpace(*protocol),
		BaseURL:              strings.TrimSpace(*baseURL),
		APIKey:               resolvedKey,
		CredentialsFile:      strings.TrimSpace(*credFile),
		ClearCredentialsFile: *clearCredFile,
		GCPProjectID:         strings.TrimSpace(*gcpProject),
		GCPLocation:          strings.TrimSpace(*gcpLocation),
		Models:               modelInputs,
		AutoFetch:            *autoFetch,
		AutoFetchLimit:       *limit,
		ModelFilter:          strings.TrimSpace(*filter),
		ReplaceModels:        *replaceModels,
		TestConnection:       *runTest,
	}
	if *enable && *disable {
		return c.emitArgError("--enable 与 --disable 不能同时指定")
	}
	if *enable {
		req.Enabled = new(true)
	} else if *disable {
		req.Enabled = new(false)
	}
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "models-endpoint":
			req.ModelsEndpoint = modelsEP
		case "generate-endpoint":
			req.GenerateEndpoint = generateEP
		case "connect-timeout-ms":
			req.ConnectTimeoutMs = connTimeout
		case "request-timeout-ms":
			req.RequestTimeoutMs = reqTimeout
		case "stream-idle-timeout-ms":
			req.StreamIdleTimeoutMs = idleTimeout
		case "max-retries":
			req.MaxRetries = maxRetries
		case "send-prompt-cache-key":
			req.SendPromptCacheKey = sendPromptCacheKey
		}
	})
	return postAndEmit(c, wire.PathBYOKUpsert, req)
}

func resolveCLIAPIKey(direct, envName string, fromStdin bool, stdin io.Reader) (string, error) {
	if fromStdin {
		if stdin == nil {
			return "", fmt.Errorf("标准输入不可用，无法读取 API Key")
		}
		raw, err := io.ReadAll(io.LimitReader(stdin, 1<<20))
		if err != nil {
			return "", fmt.Errorf("从标准输入读取 API Key 失败: %w", err)
		}
		trimmed := strings.TrimSpace(string(raw))
		if trimmed == "" {
			return "", fmt.Errorf("标准输入中未读取到非空 API Key")
		}
		return trimmed, nil
	}
	if name := strings.TrimSpace(envName); name != "" {
		val := strings.TrimSpace(os.Getenv(name))
		if val == "" {
			return "", fmt.Errorf("环境变量 %s 为空或未设置", name)
		}
		return val, nil
	}
	return strings.TrimSpace(direct), nil
}

func (c *cliContext) cmdBYOKTest(args []string) int {
	target, flags := splitLeadingPositional(args)
	fs := newQuietFlagSet("byok test")
	variantID := fs.String("variant", "", "可选：指定已保存的推理路由变体 variant_id")
	stream := fs.Bool("stream", false, "使用流式连接执行两轮工具调用探测")
	checkTools := fs.Bool("tools", false, "执行两轮工具调用探测")
	checkFast := fs.Bool("fast", false, "核验 Fast 加速档")
	all := fs.Bool("all", false, "并发测试指定服务商下全部已绑定模型")
	if err := fs.Parse(flags); err != nil {
		return c.emitFlagError(err)
	}
	if target == "" && fs.NArg() > 0 {
		target = fs.Arg(0)
	}
	if target == "" {
		return c.emitArgError("用法: studioctl byok test <provider_id|binding_id|model_id> [--variant ID] [--tools] [--stream] [--fast] [--all]")
	}
	return postAndEmit(c, wire.PathBYOKTest, wire.TestModelRequest{
		Target: target, VariantID: strings.TrimSpace(*variantID), CheckTools: *checkTools || *stream, ToolProbeStream: *stream, CheckFast: *checkFast, All: *all,
	})
}

func (c *cliContext) cmdBYOKRemove(args []string) int {
	target, flags := splitLeadingPositional(args)
	fs := newQuietFlagSet("byok remove")
	confirm := fs.Bool("confirm", false, "确认删除该服务商及全部绑定模型")
	if err := fs.Parse(flags); err != nil {
		return c.emitFlagError(err)
	}
	if target == "" && fs.NArg() > 0 {
		target = fs.Arg(0)
	}
	if target == "" {
		return c.emitArgError("用法: studioctl byok remove <provider_id> --confirm")
	}
	return postAndEmit(c, wire.PathBYOKRemove, wire.RemoveProviderRequest{ProviderID: target, Confirm: *confirm})
}
