package prober

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Masrkai/areyousad/pkg/models"
)

// Prober defines the contract for executing health checks against targets.
type Prober interface {
	Probe(ctx context.Context, target models.Target) models.ProbeResult
}

// DefaultProber implements Prober using Go's standard library.
type DefaultProber struct {
	httpClient *http.Client
}

// NewDefaultProber creates a Prober with a shared HTTP client.
func NewDefaultProber() *DefaultProber {
	return &DefaultProber{
		httpClient: &http.Client{
			Transport: &http.Transport{
				DisableKeepAlives: false,
				MaxIdleConns:      100,
				IdleConnTimeout:   90 * time.Second,
			},
		},
	}
}

// Probe executes the appropriate check based on the target's protocol.
func (p *DefaultProber) Probe(ctx context.Context, target models.Target) models.ProbeResult {
	start := time.Now()

	addr := target.Address
	addr = strings.TrimPrefix(addr, "http://")
	addr = strings.TrimPrefix(addr, "https://")

	isIP := net.ParseIP(addr) != nil

	var result models.ProbeResult
	if target.Protocol == models.ProtocolTCP {
		result = p.probeTCP(ctx, target, addr, start)
	} else {
		result = p.probeHTTP(ctx, target, addr, isIP, start)
	}

	result.Latency = time.Since(start)
	return result
}

func (p *DefaultProber) probeHTTP(ctx context.Context, target models.Target, addr string, isIP bool, start time.Time) models.ProbeResult {
	result := models.ProbeResult{
		TargetName: target.Name,
		Timestamp:  start,
	}

	scheme := string(target.Protocol)
	if scheme == "" {
		scheme = "https"
	}

	host := addr
	if target.Port != 0 && target.Port != 443 && target.Port != 80 {
		host = net.JoinHostPort(addr, strconv.Itoa(target.Port))
	}

	reqURL := fmt.Sprintf("%s://%s%s", scheme, host, target.Path)
	req, err := http.NewRequestWithContext(ctx, target.Method, reqURL, nil)
	if err != nil {
		result.Error = fmt.Sprintf("build request: %v", err)
		return result
	}

	if isIP && target.ForceHost != "" {
		req.Host = target.ForceHost
	} else if !isIP {
		req.Host = addr
	}

	for k, v := range target.Headers {
		req.Header.Set(k, v)
	}
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", "DownDetector/1.0")
	}

	client := p.httpClient
	if isIP && target.Protocol == models.ProtocolHTTPS {
		tr := &http.Transport{
			TLSClientConfig:     &tls.Config{InsecureSkipVerify: true},
			DisableKeepAlives:   false,
			MaxIdleConns:        100,
			IdleConnTimeout:     90 * time.Second,
			TLSHandshakeTimeout: 5 * time.Second,
		}
		client = &http.Client{Transport: tr}
	}

	return p.executeHTTP(client, req, target, result)
}

func (p *DefaultProber) executeHTTP(client *http.Client, req *http.Request, target models.Target, result models.ProbeResult) models.ProbeResult {
	resp, err := client.Do(req)
	if err != nil {
		result.Error = fmt.Sprintf("http request: %v", err)
		if urlErr, ok := err.(*url.Error); ok && urlErr.Timeout() {
			result.Error = "timeout: " + result.Error
		}
		return result
	}
	defer resp.Body.Close()

	result.StatusCode = resp.StatusCode
	result.DNSResolved = true

	if resp.StatusCode != target.ExpectedStatus {
		result.Error = fmt.Sprintf("unexpected status %d (expected %d)", resp.StatusCode, target.ExpectedStatus)
		return result
	}

	if target.BodyMatch != "" {
		body, err := io.ReadAll(io.LimitReader(resp.Body, 8192))
		if err != nil {
			result.Error = fmt.Sprintf("read body: %v", err)
			return result
		}
		if !strings.Contains(string(body), target.BodyMatch) {
			result.Error = fmt.Sprintf("body mismatch: expected %q", target.BodyMatch)
			return result
		}
	}

	result.Success = true
	return result
}

func (p *DefaultProber) probeTCP(ctx context.Context, target models.Target, addr string, start time.Time) models.ProbeResult {
	result := models.ProbeResult{
		TargetName: target.Name,
		Timestamp:  start,
	}

	host := addr
	if target.Port != 0 {
		host = net.JoinHostPort(addr, strconv.Itoa(target.Port))
	}

	dialer := &net.Dialer{Timeout: time.Duration(target.Timeout) * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", host)
	if err != nil {
		result.Error = fmt.Sprintf("tcp connect: %v", err)
		return result
	}
	conn.Close()

	result.Success = true
	result.DNSResolved = true
	return result
}
