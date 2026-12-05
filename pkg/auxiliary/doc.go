// Package auxiliary 负责与上游 LLM 交互的辅助推理能力，包含会话标题生成与提示词优化。
// 本包仅依赖 pkg/model 与 pkg/network，不读取宿主会话目录、历史索引或 SQLite 数据库。
package auxiliary
