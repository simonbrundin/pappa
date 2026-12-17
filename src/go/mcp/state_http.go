package mcp

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

// httpGetReviewState returns the persisted review for an account and folder,
// so the web UI can resume exactly where it left off after a reload or a
// mailagent restart.
func (s *Server) httpGetReviewState(w http.ResponseWriter, r *http.Request, path string) {
	account := accountFromPath(path)
	accountCfg, err := s.accountByName(account)
	if err != nil {
		writeAccountError(w, err)
		return
	}

	folder := r.URL.Query().Get("folder")
	if folder == "" {
		folder = s.defaultFolder(accountCfg)
	}

	writeJSON(w, 200, s.state.reviewState(analysisKey(account, folder), folder))
}

// httpUpdateProgress saves the position in the queue and which emails the
// user skipped manually. The review queue and analyses themselves are saved
// by the analyze and decision endpoints.
func (s *Server) httpUpdateProgress(w http.ResponseWriter, r *http.Request, path string) {
	account := accountFromPath(path)
	accountCfg, err := s.accountByName(account)
	if err != nil {
		writeAccountError(w, err)
		return
	}

	var req struct {
		Folder      string   `json:"folder"`
		ActiveIndex int      `json:"activeIndex"`
		Skipped     []uint32 `json:"skipped"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && err != io.EOF {
		writeError(w, 400, err.Error())
		return
	}

	folder := req.Folder
	if folder == "" {
		folder = s.defaultFolder(accountCfg)
	}
	if req.ActiveIndex < 0 {
		writeError(w, 400, "activeIndex kan inte vara negativt")
		return
	}

	if err := s.storeProgress(account, folder, req.ActiveIndex, req.Skipped); err != nil {
		writeError(w, 500, fmt.Sprintf("kunde inte spara granskningspositionen: %v", err))
		return
	}

	writeJSON(w, 200, map[string]interface{}{"success": true})
}
