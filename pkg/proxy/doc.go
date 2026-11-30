// Package proxy 实现本地环回 HTTP 模型网关（Server）、请求安全边界校验、官方代理管线、
// 控制面分流与 BYOK 自定义协议转换。
//
// 子包划分：byok（路由匹配与上游 URL 构造）、codec（NeutralRequest/NeutralChunk 跨协议编解码）、
// inflight（在途会话追踪）、requestctx（上下文画像与客户端来源解析）、sse（流式增量观测与工具摘要）。
//
// 边界约束：
//   - 保持环回监听、Host/Origin 校验与防自环机制，不作为通用系统 HTTP 代理暴露；
//   - 生成流坚持有界增量处理与错误传播，异常 EOF 不伪装正常完成，控制面不套用聊天重试策略。
package proxy
