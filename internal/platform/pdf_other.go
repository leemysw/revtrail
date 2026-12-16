//go:build !darwin

// INPUT: 本地 PDF 文件路径。
// OUTPUT: OpenPDF 在非 macOS 平台的占位实现（返回 errors.ErrUnsupported）。
// POS: 非 macOS 平台上的 PDF 引擎端口实现，供上层回退到 WebView 或降级视图。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package platform

import "errors"

// OpenPDF returns errors.ErrUnsupported on platforms without PDFKit.
func OpenPDF(string) (PDFDoc, error) {
	return nil, errors.ErrUnsupported
}
