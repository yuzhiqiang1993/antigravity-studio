package network

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"syscall"
)

// TransportFailure 只读取错误链里的协议、系统调用和网络类型，展示文案不作为判断依据。
type TransportFailure uint8

const (
	TransportUnknown TransportFailure = iota
	TransportTimeout
	TransportProxy
	TransportSOCKS
	TransportDNS
	TransportRefused
	TransportCertificate
	TransportTLS
	TransportInterrupted
	TransportUnreachable
)

func TransportFailureOf(err error) TransportFailure {
	if err == nil || errors.Is(err, context.Canceled) {
		return TransportUnknown
	}
	var networkError net.Error
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &networkError) && networkError.Timeout()) {
		return TransportTimeout
	}
	if isTLSCertificateError(err) {
		return TransportCertificate
	}
	var header tls.RecordHeaderError
	var alert tls.AlertError
	if errors.As(err, &header) || errors.As(err, &alert) {
		return TransportTLS
	}
	var op *net.OpError
	if errors.As(err, &op) {
		switch op.Op {
		case "proxyconnect":
			return TransportProxy
		case "socks connect":
			return TransportSOCKS
		}
	}
	if _, ok := errors.AsType[*net.DNSError](err); ok {
		return TransportDNS
	}
	if errors.Is(err, syscall.ECONNREFUSED) {
		return TransportRefused
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, syscall.EPIPE) || errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.ECONNABORTED) {
		return TransportInterrupted
	}
	if op != nil || errors.Is(err, syscall.ENETUNREACH) || errors.Is(err, syscall.EHOSTUNREACH) {
		return TransportUnreachable
	}
	return TransportUnknown
}

func isTLSCertificateError(err error) bool {
	var verification *tls.CertificateVerificationError
	var unknownAuth x509.UnknownAuthorityError
	var hostErr x509.HostnameError
	var invalidErr x509.CertificateInvalidError
	var sysRootsErr x509.SystemRootsError
	return errors.As(err, &verification) || errors.As(err, &unknownAuth) || errors.As(err, &hostErr) ||
		errors.As(err, &invalidErr) || errors.As(err, &sysRootsErr)
}
