// Command server is the WGCNA dashboard: HTTP API + Rust worker orchestration
// + embedded frontend, wrapped in a native WebView window. Native Rust helpers
// are installed as sidecars next to this executable.
package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	webview "github.com/webview/webview_go"

	"github.com/XiaoWang-SXAU-Lab/wgcna-dashboard/internal/ai"
	"github.com/XiaoWang-SXAU-Lab/wgcna-dashboard/internal/api"
	"github.com/XiaoWang-SXAU-Lab/wgcna-dashboard/internal/job"
	"github.com/XiaoWang-SXAU-Lab/wgcna-dashboard/internal/regutrace"
	"github.com/XiaoWang-SXAU-Lab/wgcna-dashboard/internal/web"
	"github.com/XiaoWang-SXAU-Lab/wgcna-dashboard/internal/worker"
)

func main() {
	workerBin := resolveWorker()
	jobsDir := os.Getenv("WGCNA_JOBS_DIR")
	if jobsDir == "" {
		// Expression data lives here, so prefer a per-user location over the shared temp dir.
		if cacheDir, err := os.UserCacheDir(); err == nil {
			jobsDir = filepath.Join(cacheDir, "rsWGCNA", "jobs")
		} else {
			jobsDir = filepath.Join(os.TempDir(), "wgcna-jobs")
		}
	}

	configRoot, err := os.UserConfigDir()
	if err != nil {
		log.Fatal(err)
	}
	if runtime.GOOS == "windows" && os.Getenv("LOCALAPPDATA") != "" {
		configRoot = os.Getenv("LOCALAPPDATA")
	}
	cacheRoot, err := os.UserCacheDir()
	if err != nil {
		log.Fatal(err)
	}
	packRoot := resolvePackRoot(configRoot)
	manager := job.NewManager(jobsDir, workerBin, runtime.NumCPU())
	handler := api.NewHandler(manager)
	reguManager := regutrace.NewManager(filepath.Join(cacheRoot, "rsWGCNA-explore", "regutrace"), resolveRegutrace(), packRoot)
	if toolRoot := resolveBundledDir("tools"); toolRoot != "" {
		reguManager.SetToolRoot(toolRoot)
	}
	reguHandler := api.NewRegutraceHandler(reguManager)
	projects, err := api.NewProjectHandler(workerBin, filepath.Join(configRoot, "rsWGCNA-explore"), filepath.Join(cacheRoot, "rsWGCNA-explore", "staging"))
	if err != nil {
		log.Fatalf("projects: %v", err)
	}

	aiStore, err := ai.NewStore()
	if err != nil {
		log.Fatalf("ai store: %v", err)
	}
	aiHandler := api.NewAI(aiStore, jobsDir)

	mux := http.NewServeMux()
	handler.Register(mux)
	reguHandler.Register(mux)
	projects.Register(mux)
	aiHandler.Register(mux)
	mux.Handle("/", web.Handler())

	// Pick a localhost port: WGCNA_PORT wins (used by the TBtools plugin and
	// headless embeds), otherwise the OS picks a free port.
	port := 0
	if p := os.Getenv("WGCNA_PORT"); p != "" {
		if n, err := strconv.Atoi(p); err == nil && n > 0 && n < 65536 {
			port = n
		}
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		log.Fatalf("bind: %v", err)
	}
	port = ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	baseURL := fmt.Sprintf("http://127.0.0.1:%d", port)

	srv := &http.Server{Addr: fmt.Sprintf("127.0.0.1:%d", port), Handler: api.CrossSiteGuard(mux)}
	go func() {
		log.Printf("rsWGCNA listening on %s (worker=%s jobs=%s)", baseURL, workerBin, jobsDir)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server: %v", err)
		}
	}()

	waitReady(baseURL)

	// Stop running workers and scans on exit, whether the window closed or the
	// process received a signal; otherwise their child processes outlive the app.
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	var shutdownOnce sync.Once
	shutdown := func() {
		shutdownOnce.Do(func() {
			manager.Shutdown()
			reguManager.Shutdown()
			projects.Shutdown()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = srv.Shutdown(ctx)
		})
	}
	go func() {
		<-stop
		shutdown()
		os.Exit(0)
	}()

	// headless mode (servers / CI): keep serving without a window
	if os.Getenv("WGCNA_NO_WEBVIEW") != "" {
		<-stop
		shutdown()
		return
	}

	startPath := os.Getenv("WGCNA_START_PATH")
	if !strings.HasPrefix(startPath, "/") || strings.HasPrefix(startPath, "//") {
		startPath = ""
	}
	openWindow(baseURL + startPath)

	shutdown()
}

func waitReady(baseURL string) {
	client := &http.Client{Timeout: 2 * time.Second}
	for i := 0; i < 100; i++ {
		resp, err := client.Get(baseURL)
		if err == nil {
			resp.Body.Close()
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	log.Printf("warning: server not ready at %s", baseURL)
}

// openWindow opens a native WebView window (WKWebView on macOS, WebView2 on
// Windows) pointing at the embedded server.
func openWindow(baseURL string) {
	w := webview.New(false)
	defer w.Destroy()
	w.SetTitle("rsWGCNA")
	w.SetSize(1280, 800, webview.HintNone)
	configureFileDialogs(w.Window())
	w.Navigate(baseURL)
	w.Run()
}

// resolveBundledDir finds an installer-bundled directory next to the
// executable. macOS .app builds place Resources one level above MacOS.
func resolveBundledDir(name string) string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	dir := filepath.Dir(exe)
	candidates := []string{filepath.Join(dir, name)}
	if runtime.GOOS == "darwin" {
		candidates = append(candidates, filepath.Join(dir, "..", "Resources", name))
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate
		}
	}
	return ""
}

// resolvePackRoot prefers an explicit developer override, then installer
// bundles, then the per-user configuration directory.
func resolvePackRoot(configRoot string) string {
	if value := strings.TrimSpace(os.Getenv("WGCNA_REGUTRACE_PACKS")); value != "" {
		return value
	}
	if bundled := resolveBundledDir("packs"); bundled != "" {
		return bundled
	}
	return filepath.Join(configRoot, "rsWGCNA-explore", "regutrace-packs")
}

// resolveWorker locates WGCNA_WORKER or the rs-wgcna-worker sidecar next to the
// application. Sidecars are shipped by the installer; no EXE is released to a
// temporary directory at runtime.
func resolveWorker() string {
	p, err := worker.Resolve()
	if err != nil {
		log.Fatalf("no worker available: %v", err)
	}
	return p
}

// resolveRegutrace locates WGCNA_REGUTRACE or the regutrace sidecar next to the
// application. A missing binary is non-fatal: the toolkit reports an actionable
// error when a job is started.
func resolveRegutrace() string {
	p, err := regutrace.Resolve()
	if err == nil {
		return p
	}
	log.Printf("warning: no ReguTrace binary available: %v", err)
	return ""
}
