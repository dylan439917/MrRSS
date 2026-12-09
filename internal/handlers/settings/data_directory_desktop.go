//go:build !server

package settings

import (
	"MrRSS/internal/handlers/core"
	"MrRSS/internal/handlers/response"
	"MrRSS/internal/utils/fileutil"
	"github.com/wailsapp/wails/v3/pkg/application"
	"net/http"
)

// @Summary      Choose a data directory
// @Description  Desktop only: open a folder picker and return the chosen path. Returns 501 in server mode.
// @Tags         settings
// @Produce      json
// @Success      200  {object}  map[string]string  "Chosen path (path; empty when cancelled)"
// @Failure      409  {string}  string  "The directory is set by the launch configuration"
// @Failure      501  {string}  string  "Not available in server mode"
// @Router       /settings/data-directory/select [post]
func HandleSelectDataDirectory(h *core.Handler, w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if !fileutil.DesktopStorageManaged() {
		http.Error(w, "directory controlled by launch configuration", http.StatusConflict)
		return
	}
	app, ok := h.App.(*application.App)
	if !ok {
		w.WriteHeader(http.StatusNotImplemented)
		return
	}
	path, err := app.Dialog.OpenFileWithOptions(&application.OpenFileDialogOptions{Title: "MrRSS", CanChooseDirectories: true, CanChooseFiles: false}).PromptForSingleSelection()
	if err != nil {
		response.Error(w, err, http.StatusInternalServerError)
		return
	}
	response.JSON(w, map[string]string{"path": path})
}
