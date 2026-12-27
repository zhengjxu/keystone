# ADR — 架构决策记录（Architecture Decision Records）

> **原则**：每次重大技术选型或架构折衷必须形成一条编号 ADR，明确记录「为何选 A、为何否决 B、哪些边界不可回退」，只追加不改写，防止跨会话盲目推翻已拍板的设计。新增替代性 ADR 推翻旧方案时，必须**双向标注**——在旧 ADR 头部状态行与下方决策索引表同时标明 `Superseded by ADR-XXXX` 并原文留档。全仓导航见 [TREE.md](../TREE.md)。

## 决策索引

| 编号 | 标题 | 状态 | 日期 |
| :--- | :--- | :---: | :--- |
| [ADR-0001](0001-go-single-binary-zero-frontmatter-companion-site.md) | 采用 Go 单二进制自包含实现零侵入工程伴生文档框架 | `Accepted` | 2026-12-26 |
| [ADR-0002](0002-unified-skill-absorbing-repo-contracts-guard.md) | 将伴生文档能力与 repo-contracts-guard 合并为单一 Skill | `Accepted` | 2026-12-26 |

---

## 新增 ADR 模板

文件命名：`docs/adr/NNNN-short-kebab-title.md`（现行 ADR 保持精炼 `≤ 6 KiB`；可选状态值：`Proposed` / `Accepted` / `Rejected` / `Superseded by ADR-XXXX`）。
