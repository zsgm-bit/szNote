// SPDX-License-Identifier: Apache-2.0
// Copyright (c) 2026 szNote authors <https://github.com/zsgm-bit/szNote>
// 授权：Apache License 2.0（全文见 LICENSE）。

package main

// 新版本检查与一键自更新。仅用标准库。
//
// 版本由构建时注入：go build -ldflags="-X main.appVersion=v1.0.20"
// 未注入时显示 "dev"，此时只报告最新版本、不提示升级（避免本地开发构建反复弹窗）。
//
// 自更新边界：
//   - 容器部署（/.dockerenv 或 SZN_CONTAINER=1）不支持在进程内替换二进制，
//     接口会返回明确的 compose 升级命令，前端展示指引而不是假装成功。
//   - 裸二进制部署：下载对应平台产物 → 校验 sha256 → 试运行新二进制 →
//     写 <exe>.new → 启动独立守护脚本等待旧进程退出 → 替换并重新拉起。
//   - 与配置文件升级无关：config.json 始终由用户维护，更新不会覆盖。

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// appVersion 由 CI 在构建时通过 -ldflags 注入；源码直接运行时为 dev。
var appVersion = "dev"

const (
	releaseAPI     = "https://api.github.com/repos/zsgm-bit/szNote/releases/latest"
	updateCacheMS  = 30 * 60 * 1000 // 版本检查结果缓存 30 分钟
	updateMaxAsset = 300 << 20      // 单个更新包下载上限 300 MB
)

// ghAsset / ghRelease 只解析用到的 GitHub Releases 字段。
type ghAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}

type ghRelease struct {
	TagName     string    `json:"tag_name"`
	HTMLURL     string    `json:"html_url"`
	PublishedAt string    `json:"published_at"`
	Body        string    `json:"body"`
	Assets      []ghAsset `json:"assets"`
}

var (
	updateCacheMu   sync.Mutex
	updateCacheRel  ghRelease
	updateCacheErr  string
	updateCacheAt   int64 // Unix 毫秒
	updateRunningMu sync.Mutex
	updateRunning   bool

	// httpServer 由 main 赋值；自更新在守护脚本接管后主动关闭当前服务。
	httpServer *http.Server
)

// versionFromEnv 允许在测试 / 私有镜像指向自建的 releases 镜像接口。
func releaseAPIURL() string {
	if v := envOr("SZN_UPDATE_API", ""); v != "" {
		return v
	}
	return releaseAPI
}

// fetchRelease 拉取最新 release，带 30 分钟缓存；force=true 跳过缓存。
// 返回 (release, errorText)；网络失败不抛给前端为 500，而是带 error 正常返回。
func fetchRelease(force bool) (ghRelease, string) {
	updateCacheMu.Lock()
	defer updateCacheMu.Unlock()
	now := time.Now().UnixMilli()
	if !force && updateCacheAt > 0 && now-updateCacheAt < updateCacheMS {
		return updateCacheRel, updateCacheErr
	}
	client := &http.Client{Timeout: 8 * time.Second}
	req, err := http.NewRequest(http.MethodGet, releaseAPIURL(), nil)
	if err != nil {
		return ghRelease{}, "构造更新请求失败：" + err.Error()
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "szNote/"+appVersion)
	resp, err := client.Do(req)
	if err != nil {
		updateCacheRel, updateCacheErr, updateCacheAt = ghRelease{}, "无法连接更新服务器："+err.Error(), now
		return ghRelease{}, updateCacheErr
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		updateCacheRel, updateCacheErr, updateCacheAt = ghRelease{}, fmt.Sprintf("更新服务器返回 %d", resp.StatusCode), now
		return ghRelease{}, updateCacheErr
	}
	var rel ghRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&rel); err != nil {
		updateCacheRel, updateCacheErr, updateCacheAt = ghRelease{}, "解析更新信息失败："+err.Error(), now
		return ghRelease{}, updateCacheErr
	}
	if rel.TagName == "" {
		updateCacheRel, updateCacheErr, updateCacheAt = ghRelease{}, "更新信息缺少版本号", now
		return ghRelease{}, updateCacheErr
	}
	// 发布说明可能很长，前端只展示摘要，缓存里截断以控制内存。
	if len(rel.Body) > 4000 {
		rel.Body = rel.Body[:4000] + "\n…（完整说明见发布页）"
	}
	updateCacheRel, updateCacheErr, updateCacheAt = rel, "", now
	return rel, ""
}

// parseVersion 把 v1.0.20 / 1.0.20 这类版本解析为可比较的三元组。
// 无法解析的段按 0 处理，带后缀（1.0.20-beta）也只取前导数字。
func parseVersion(s string) [3]int {
	var out [3]int
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	s = strings.SplitN(s, "-", 2)[0]
	for i, part := range strings.Split(s, ".") {
		if i >= 3 {
			break
		}
		n, err := strconv.Atoi(part)
		if err == nil && n >= 0 {
			out[i] = n
		}
	}
	return out
}

func versionNewer(latest, current string) bool {
	if current == "dev" || current == "" || latest == "" {
		return false // 开发构建不提示升级，避免本地调试反复弹窗
	}
	a, b := parseVersion(latest), parseVersion(current)
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}

// assetForRelease 找到当前平台对应的发布产物。
// CI 打包命名（见 build.yml）：sznote_<goos>_<goarch>.tar.gz / sznote_windows_<goarch>.zip
func assetForRelease(rel ghRelease) (ghAsset, bool) {
	name := fmt.Sprintf("sznote_%s_%s", runtime.GOOS, runtime.GOARCH)
	if runtime.GOOS == "windows" {
		name += ".zip"
	} else {
		name += ".tar.gz"
	}
	for _, a := range rel.Assets {
		if a.Name == name && a.BrowserDownloadURL != "" {
			return a, true
		}
	}
	return ghAsset{}, false
}

// inContainer 判断是否为容器部署：容器里替换自身二进制既无效（重启即丢失）
// 也常被只读根文件系统拦住，应引导用户升级镜像。
func inContainer() bool {
	if os.Getenv("SZN_CONTAINER") == "1" {
		return true
	}
	if _, err := os.Stat("/.dockerenv"); err == nil {
		return true
	}
	return false
}

// selfUpdateSupported 当前部署方式能否一键自更新。
func selfUpdateSupported() bool {
	if inContainer() {
		return false
	}
	_, err := os.Executable()
	return err == nil
}

// GET /api/version —— 公开接口（与 health 一致），供首页/编辑器在未登录时也显示更新提示。
func apiVersion(w http.ResponseWriter, r *http.Request) {
	force := r.URL.Query().Get("force") == "1"
	rel, errText := fetchRelease(force)
	latest := strings.TrimPrefix(rel.TagName, "v")
	available := errText == "" && versionNewer(latest, strings.TrimPrefix(appVersion, "v"))
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"current":      strings.TrimPrefix(appVersion, "v"),
		"latest":       latest,
		"available":    available,
		"url":          rel.HTMLURL,
		"published_at": rel.PublishedAt,
		"notes":        rel.Body,
		"self_update":  selfUpdateSupported(),
		"container":    inContainer(),
		"error":        errText,
	})
}

// downloadToFile 下载单个资产，带大小上限，避免恶意 Content-Length 拖垮磁盘。
func downloadToFile(client *http.Client, url, dst string) error {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "szNote/"+appVersion)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("下载失败：HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength > updateMaxAsset {
		return fmt.Errorf("更新包过大（%d MB）", resp.ContentLength>>20)
	}
	f, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, io.LimitReader(resp.Body, updateMaxAsset))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// verifyChecksum 用发布包自带的 checksums.txt 校验资产 sha256。
func verifyChecksum(client *http.Client, rel ghRelease, asset ghAsset, assetPath string) error {
	var sums ghAsset
	for _, a := range rel.Assets {
		if a.Name == "checksums.txt" {
			sums = a
			break
		}
	}
	if sums.BrowserDownloadURL == "" {
		return fmt.Errorf("发布包缺少 checksums.txt，拒绝更新")
	}
	tmp, err := os.CreateTemp("", "sznote-checksums-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err := downloadToFile(client, sums.BrowserDownloadURL, name); err != nil {
		tmp.Close()
		return err
	}
	tmp.Close()
	b, err := os.ReadFile(name)
	if err != nil {
		return err
	}
	want := ""
	for _, line := range strings.Split(string(b), "\n") {
		fields := strings.Fields(line)
		// sha256sum 在部分平台输出 "hash *file"（二进制模式标记），统一剥掉前导 *
		if len(fields) >= 2 && strings.TrimPrefix(fields[1], "*") == asset.Name {
			want = strings.ToLower(fields[0])
			break
		}
	}
	if want == "" {
		return fmt.Errorf("checksums.txt 中没有 %s 的校验值", asset.Name)
	}
	f, err := os.Open(assetPath)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	got := hex.EncodeToString(h.Sum(nil))
	if got != want {
		return fmt.Errorf("sha256 校验失败（期望 %s，实际 %s）", want, got)
	}
	return nil
}

// extractBinary 从 tar.gz / zip 里取出真正的可执行文件，写到 outPath。
// 只取文件名以 sznote_ 开头的普通文件，并用 filepath.Base 防路径穿越。
func extractBinary(assetPath, outPath string) error {
	tmp := outPath + ".tmp"
	if strings.HasSuffix(assetPath, ".zip") {
		zr, err := zip.OpenReader(assetPath)
		if err != nil {
			return err
		}
		defer zr.Close()
		for _, f := range zr.File {
			base := filepath.Base(f.Name)
			if f.FileInfo().IsDir() || !strings.HasPrefix(base, "sznote_") {
				continue
			}
			return extractZipEntry(f, tmp, outPath)
		}
		return fmt.Errorf("更新包中没有找到二进制文件")
	}
	f, err := os.Open(assetPath)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		base := filepath.Base(h.Name)
		if h.Typeflag != tar.TypeReg || !strings.HasPrefix(base, "sznote_") {
			continue
		}
		out, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o700)
		if err != nil {
			return err
		}
		_, err = io.Copy(out, tr)
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			os.Remove(tmp)
			return err
		}
		return os.Rename(tmp, outPath)
	}
	return fmt.Errorf("更新包中没有找到二进制文件")
}

func extractZipEntry(f *zip.File, tmp, outPath string) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	out, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o700)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, rc)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, outPath)
}

// shellQuote / cmdQuote 为重启脚本安全转义路径与参数。
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
func cmdQuote(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
}

// launchUpdater 启动一个脱离当前进程的脚本：等旧进程退出 → 替换二进制 → 拉起新进程。
// 脚本自身位于系统临时目录，不依赖工作目录；运行在 Windows 时用 cmd /c start 脱离。
func launchUpdater(exePath, newPath string) error {
	pid := os.Getpid()
	dir := filepath.Dir(exePath)
	args := os.Args[1:]

	var scriptPath string
	if runtime.GOOS == "windows" {
		f, err := os.CreateTemp("", "sznote-update-*.cmd")
		if err != nil {
			return err
		}
		scriptPath = f.Name()
		var b strings.Builder
		b.WriteString("@echo off\nsetlocal\n:wait\n")
		fmt.Fprintf(&b, "tasklist /FI \"PID eq %d\" 2>NUL | findstr /I /C:\"%d\" >NUL\n", pid, pid)
		b.WriteString("if not errorlevel 1 (\n  ping -n 2 127.0.0.1 >NUL\n  goto wait\n)\n")
		fmt.Fprintf(&b, "move /Y %s %s >NUL\n", cmdQuote(newPath), cmdQuote(exePath))
		fmt.Fprintf(&b, "cd /d %s\n", cmdQuote(dir))
		// 用绝对路径启动，避免 start 的工作目录语义差异
		fmt.Fprintf(&b, "start \"\" %s", cmdQuote(exePath))
		for _, a := range args {
			fmt.Fprintf(&b, " %s", cmdQuote(a))
		}
		b.WriteString("\ndel /Q \"%~f0\"\n")
		if _, err := f.WriteString(b.String()); err != nil {
			f.Close()
			return err
		}
		f.Close()
		cmd := exec.Command("cmd", "/c", "start", "/b", "/min", "cmd", "/c", scriptPath)
		return cmd.Start()
	}

	f, err := os.CreateTemp("", "sznote-update-*.sh")
	if err != nil {
		return err
	}
	scriptPath = f.Name()
	var b strings.Builder
	b.WriteString("#!/bin/sh\n")
	fmt.Fprintf(&b, "pid=%d\n", pid)
	fmt.Fprintf(&b, "new=%s\nexe=%s\ndir=%s\n", shellQuote(newPath), shellQuote(exePath), shellQuote(dir))
	b.WriteString("i=0\nwhile [ $i -lt 120 ]; do\n  kill -0 \"$pid\" 2>/dev/null || break\n  sleep 0.5\n  i=$((i+1))\ndone\n")
	b.WriteString("mv -f \"$new\" \"$exe\" && chmod 755 \"$exe\"\n")
	b.WriteString("cd \"$dir\" || exit 1\n")
	b.WriteString("exec \"./$(basename \"$exe\")\"")
	for _, a := range args {
		fmt.Fprintf(&b, " %s", shellQuote(a))
	}
	b.WriteString("\n")
	if _, err := f.WriteString(b.String()); err != nil {
		f.Close()
		return err
	}
	f.Close()
	_ = os.Chmod(scriptPath, 0o700)
	// nohup + 后台子 shell：脱离本进程的会话，旧进程退出后脚本仍继续执行。
	cmd := exec.Command("sh", "-c", "nohup sh "+shellQuote(scriptPath)+" >/dev/null 2>&1 &")
	return cmd.Start()
}

// POST /api/update —— 一键自更新。需要站点登录 + 同源，避免被第三方页面触发。
func apiUpdate(w http.ResponseWriter, r *http.Request) {
	updateRunningMu.Lock()
	if updateRunning {
		updateRunningMu.Unlock()
		fail(w, http.StatusConflict, "已有更新任务在进行中")
		return
	}
	updateRunning = true
	updateRunningMu.Unlock()
	defer func() {
		updateRunningMu.Lock()
		updateRunning = false
		updateRunningMu.Unlock()
	}()

	if inContainer() {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"ok": false, "container": true,
			"error": "容器部署无法在进程内替换二进制。请在宿主机执行：docker compose pull && docker compose up -d",
		})
		return
	}
	rel, errText := fetchRelease(true)
	if errText != "" {
		fail(w, http.StatusBadGateway, errText)
		return
	}
	latest := strings.TrimPrefix(rel.TagName, "v")
	if !versionNewer(latest, strings.TrimPrefix(appVersion, "v")) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "updated": false, "latest": latest, "error": "已经是最新版本"})
		return
	}
	asset, ok := assetForRelease(rel)
	if !ok {
		fail(w, http.StatusBadRequest, fmt.Sprintf("该版本没有提供 %s/%s 的更新包，请到发布页手动下载", runtime.GOOS, runtime.GOARCH))
		return
	}
	exePath, err := os.Executable()
	if err != nil {
		fail(w, http.StatusInternalServerError, "无法定位当前程序："+err.Error())
		return
	}
	client := &http.Client{Timeout: 2 * time.Minute}
	tmpDir, err := os.MkdirTemp("", "sznote-update-*")
	if err != nil {
		fail(w, http.StatusInternalServerError, "无法创建临时目录")
		return
	}
	defer os.RemoveAll(tmpDir)
	assetPath := filepath.Join(tmpDir, asset.Name)
	if err := downloadToFile(client, asset.BrowserDownloadURL, assetPath); err != nil {
		fail(w, http.StatusBadGateway, "下载更新包失败："+err.Error())
		return
	}
	if err := verifyChecksum(client, rel, asset, assetPath); err != nil {
		fail(w, http.StatusBadGateway, "校验更新包失败："+err.Error())
		return
	}

	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	newPath := exePath + ".new" + ext
	if err := extractBinary(assetPath, newPath); err != nil {
		fail(w, http.StatusInternalServerError, "解压更新包失败："+err.Error())
		return
	}
	// 试运行新二进制：确认能启动且报告的版本号正确，避免把一个坏包换上去导致服务起不来。
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	out, err := exec.CommandContext(ctx, newPath, "-version").CombinedOutput()
	cancel()
	if err != nil || !strings.Contains(string(out), strings.TrimPrefix(rel.TagName, "v")) {
		os.Remove(newPath)
		detail := strings.TrimSpace(string(out))
		if err != nil {
			detail = detail + " " + err.Error()
		}
		fail(w, http.StatusBadGateway, fmt.Sprintf("新版本自检失败，已取消更新（%s）", strings.TrimSpace(detail)))
		return
	}
	if err := launchUpdater(exePath, newPath); err != nil {
		os.Remove(newPath)
		fail(w, http.StatusInternalServerError, "启动更新守护进程失败："+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "updated": true, "from": strings.TrimPrefix(appVersion, "v"),
		"to": latest, "restarting": true,
	})
	// 给响应留出 flush 时间，再由守护脚本接管替换与重启。
	go func() {
		time.Sleep(400 * time.Millisecond)
		if httpServer != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			_ = httpServer.Shutdown(ctx)
		}
	}()
}

// printVersion CLI: sznote -version
func printVersion() {
	fmt.Printf("szNote %s (%s/%s)\n", appVersion, runtime.GOOS, runtime.GOARCH)
}
