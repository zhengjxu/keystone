// Package assets 内嵌伴生站的样式、交互脚本与图表组件，运行时不访问外网。
package assets

import "embed"

// FS 是全部内嵌资产。mermaid@11.17.2 只存压缩后的，由使用者解压。
//
//go:embed style.css app.js mermaid.min.js.gz mermaid.LICENSE
var FS embed.FS
