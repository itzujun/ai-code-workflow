// Package apperr 定义可以直接展示给用户的业务错误。
package apperr

import (
	"context"
	"errors"
	"net/http"

	"github.com/zeromicro/go-zero/core/logx"
)

type Error struct {
	Status  int
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Message }

func BadRequest(code, msg string) error { return &Error{http.StatusBadRequest, code, msg} }
func Unauthorized(code, msg string) error {
	return &Error{http.StatusUnauthorized, code, msg}
}
func Forbidden(code, msg string) error { return &Error{http.StatusForbidden, code, msg} }
func NotFound(code, msg string) error  { return &Error{http.StatusNotFound, code, msg} }
func Conflict(code, msg string) error  { return &Error{http.StatusConflict, code, msg} }

type Body struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// internalError 标记非业务错误，避免把内部细节返回给页面。
type internalError struct{ err error }

func (e *internalError) Error() string { return e.err.Error() }
func (e *internalError) Unwrap() error { return e.err }

func Internal(err error) error { return &internalError{err} }

// Handle 用作 httpx 的全局错误处理。未包装的错误来自 httpx.Parse，按参数错误处理。
func Handle(ctx context.Context, err error) (int, any) {
	var ae *Error
	if errors.As(err, &ae) {
		return ae.Status, Body{ae.Code, ae.Message}
	}
	var ie *internalError
	if errors.As(err, &ie) {
		logx.WithContext(ctx).Errorf("internal error: %v", ie.err)
		return http.StatusInternalServerError, Body{"internal", "服务内部错误，请查看后端日志"}
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return http.StatusGatewayTimeout, Body{"timeout", "操作超时，请稍后重试"}
	}
	return http.StatusBadRequest, Body{"invalid_request", "请求参数有误：" + err.Error()}
}
