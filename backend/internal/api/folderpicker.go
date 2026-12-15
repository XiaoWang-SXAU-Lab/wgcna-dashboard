package api

import (
	"net/http"
	"os/exec"
	"runtime"
	"strings"
)

// pickFolder opens a native directory picker and returns the selected path.
func (h *Handler) pickFolder(w http.ResponseWriter, r *http.Request) {
	var out []byte
	var err error

	switch runtime.GOOS {
	case "darwin":
		out, err = exec.Command("osascript", "-e", `POSIX path of (choose folder with prompt "选择输出目录")`).Output()
	case "windows":
		ps := `Add-Type -AssemblyName System.Windows.Forms,System.Drawing; [System.Windows.Forms.Application]::EnableVisualStyles(); $o = New-Object System.Windows.Forms.Form; $o.TopMost = $true; $o.ShowInTaskbar = $false; $o.StartPosition = 'Manual'; $o.Location = New-Object System.Drawing.Point(-32000,-32000); $o.Show(); $o.Activate(); $d = New-Object System.Windows.Forms.FolderBrowserDialog; if ($d.ShowDialog($o) -eq 'OK') { $d.SelectedPath }; $o.Close()`
		out, err = exec.Command("powershell", "-NoProfile", "-Command", ps).Output()
	default:
		http.Error(w, "folder picker not supported on this platform", http.StatusNotImplemented)
		return
	}

	if err != nil {
		http.Error(w, "cancelled", http.StatusBadRequest)
		return
	}
	dir := strings.TrimSpace(string(out))
	if dir == "" {
		http.Error(w, "cancelled", http.StatusBadRequest)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"dir": dir})
}
