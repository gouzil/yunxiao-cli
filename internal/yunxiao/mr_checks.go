package yunxiao

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gouzil/yunxiao-cli/internal/api"
)

type MergeRequestChecksRequest struct {
	Organization   string
	RepositoryID   string
	MergeRequestID string
	PatchSetBizID  string
}

// Preserve the native check item fields and distinguish a missing list from an empty list.
type MergeRequestChecksResult struct {
	PatchSetBizID  string           `json:"patchSetBizId"`
	Latest         *bool            `json:"latest"`
	Status         *string          `json:"status"`
	ItemCount      *int             `json:"itemCount"`
	DisplayType    *string          `json:"displayType"`
	CheckList      []map[string]any `json:"checkList"`
	CheckRuns      map[string]any   `json:"checkRuns"`
	CheckStatInfo  map[string]any   `json:"checkStatInfo"`
	CommitStatuses []map[string]any `json:"commitStatuses"`
	Meta           api.ResponseMeta `json:"meta"`
}

func (s ClientServices) listMergeRequestPatchSets(ctx context.Context, org, repo, mr string) ([]mergeRequestPatchSet, error) {
	response := mergeRequestPatchSetResponse{}
	_, err := s.client.Do(ctx, api.Request{
		Method: http.MethodGet,
		Path:   mergeRequestRepositoryPath(org, repo, pathf("changeRequests/%s/diffs/patches", mr)),
	}, &response)
	if err != nil {
		return nil, err
	}
	return response.Data, nil
}

func (p mergeRequestPatchSet) version() *int {
	for _, version := range []*int{p.VersionNo, p.Version, p.PatchSetNo} {
		if version != nil {
			return version
		}
	}
	return nil
}

func (p mergeRequestPatchSet) timestamp() (time.Time, error) {
	return time.Parse(time.RFC3339Nano, first(p.CreatedAt, p.CreateTime, p.UpdatedAt, p.UpdateTime))
}

func latestMergePatchSet(patches []mergeRequestPatchSet, itemType, alias string) (mergeRequestPatchSet, error) {
	candidates := make([]mergeRequestPatchSet, 0, len(patches))
	seen := make(map[string]string)
	allVersioned := true
	for _, p := range patches {
		if !strings.EqualFold(p.ItemType, itemType) && !strings.EqualFold(p.ItemType, alias) {
			continue
		}
		p.ID = strings.TrimSpace(p.ID)
		if p.ID != "" {
			if commit, exists := seen[p.ID]; exists && commit != p.CommitID {
				return mergeRequestPatchSet{}, fmt.Errorf("conflicting %s patchset %s; specify a patch-set ID", itemType, p.ID)
			}
			seen[p.ID] = p.CommitID
		}
		candidates = append(candidates, p)
		allVersioned = allVersioned && p.version() != nil
	}
	if len(candidates) == 0 {
		return mergeRequestPatchSet{}, fmt.Errorf("no %s patchset; specify a patch-set ID", itemType)
	}
	if allVersioned {
		latest := *candidates[0].version()
		for _, p := range candidates {
			latest = max(latest, *p.version())
		}
		filtered := make([]mergeRequestPatchSet, 0, len(candidates))
		for _, p := range candidates {
			if *p.version() == latest {
				filtered = append(filtered, p)
			}
		}
		candidates = filtered
	}
	if len(candidates) > 1 {
		var newest time.Time
		allDated := true
		for _, p := range candidates {
			date, err := p.timestamp()
			if err != nil {
				allDated = false
				break
			}
			if date.After(newest) {
				newest = date
			}
		}
		if allDated {
			filtered := make([]mergeRequestPatchSet, 0, len(candidates))
			for _, p := range candidates {
				date, _ := p.timestamp()
				if date.Equal(newest) {
					filtered = append(filtered, p)
				}
			}
			candidates = filtered
		}
	}
	first := candidates[0]
	if first.ID == "" {
		return mergeRequestPatchSet{}, fmt.Errorf("latest %s patchset lacks an ID; specify a patch-set ID", itemType)
	}
	for _, p := range candidates[1:] {
		if p.ID != first.ID || p.CommitID != first.CommitID {
			return mergeRequestPatchSet{}, fmt.Errorf("ambiguous %s patchset; specify a patch-set ID", itemType)
		}
	}
	return first, nil
}

func (s ClientServices) GetMergeRequestChecks(ctx context.Context, request MergeRequestChecksRequest) (MergeRequestChecksResult, error) {
	patch := strings.TrimSpace(request.PatchSetBizID)
	if patch == "" {
		patches, err := s.listMergeRequestPatchSets(ctx, request.Organization, request.RepositoryID, request.MergeRequestID)
		if err != nil {
			return MergeRequestChecksResult{}, err
		}
		source, err := latestMergePatchSet(patches, "MERGE_SOURCE", "SOURCE")
		if err != nil {
			return MergeRequestChecksResult{}, err
		}
		patch = source.ID
	}
	response := api.RawBody{}
	meta, err := s.client.Do(ctx, api.Request{
		Method: http.MethodGet,
		Path:   mergeRequestRepositoryPath(request.Organization, request.RepositoryID, pathf("changeRequests/%s/ciCheckList", request.MergeRequestID)),
		Query:  []api.QueryParam{{Name: "patchSetBizId", Value: patch}},
	}, &response)
	if err != nil {
		return MergeRequestChecksResult{}, err
	}
	result, err := decodeMergeRequestChecks(response.Body)
	if err != nil {
		return MergeRequestChecksResult{}, fmt.Errorf("MR !%s patchset %s checks: %w", request.MergeRequestID, patch, err)
	}
	if result.PatchSetBizID != "" && result.PatchSetBizID != patch {
		return MergeRequestChecksResult{}, fmt.Errorf("CI checks returned an unexpected patchset for MR !%s patchset %s", request.MergeRequestID, patch)
	}
	result.PatchSetBizID = patch
	result.Meta = meta
	return result, nil
}

func decodeMergeRequestChecks(body []byte) (MergeRequestChecksResult, error) {
	var reportedPatchSet string
	for {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(body, &fields); err != nil || fields == nil {
			return MergeRequestChecksResult{}, fmt.Errorf("invalid CI checks response")
		}
		normalizeCIFields(fields)
		for _, key := range []string{"success", "result"} {
			if string(fields[key]) == "false" {
				return MergeRequestChecksResult{}, fmt.Errorf("CI checks business result is false")
			}
		}
		if value, exists := fields["patchSetBizId"]; exists {
			var patchSet string
			if err := json.Unmarshal(value, &patchSet); err != nil {
				return MergeRequestChecksResult{}, fmt.Errorf("invalid CI checks patchset identity")
			}
			if patchSet != "" {
				if reportedPatchSet != "" && patchSet != reportedPatchSet {
					return MergeRequestChecksResult{}, fmt.Errorf("conflicting CI checks patchset identities")
				}
				reportedPatchSet = patchSet
			}
		}
		var nested json.RawMessage
		for _, key := range []string{"data", "result", "body"} {
			if candidate := bytes.TrimSpace(fields[key]); len(candidate) > 0 && candidate[0] == '{' {
				nested = candidate
				break
			}
		}
		// Envelopes may contain their own status field. Prefer their actual check data.
		if nested != nil {
			body = nested
			continue
		}
		for _, key := range []string{"checkList", "checkRuns", "checkStatInfo", "commitStatuses", "latest", "status", "itemCount", "displayType"} {
			if _, exists := fields[key]; exists {
				canonicalBody, err := json.Marshal(fields)
				if err != nil {
					return MergeRequestChecksResult{}, err
				}
				result := MergeRequestChecksResult{}
				decoder := json.NewDecoder(bytes.NewReader(canonicalBody))
				decoder.UseNumber()
				if err := decoder.Decode(&result); err != nil {
					return MergeRequestChecksResult{}, fmt.Errorf("invalid CI checks response: %w", err)
				}
				for _, rows := range [][]map[string]any{result.CheckList, result.CommitStatuses} {
					for _, row := range rows {
						if row == nil {
							return MergeRequestChecksResult{}, fmt.Errorf("invalid null CI check item")
						}
						normalizeCIFields(row)
					}
				}
				normalizeCIFields(result.CheckRuns)
				normalizeCIFields(result.CheckStatInfo)
				result.PatchSetBizID = reportedPatchSet
				return result, nil
			}
		}
		return MergeRequestChecksResult{}, fmt.Errorf("CI checks response contains no check data")
	}
}

// The live endpoint uses snake_case; expose known fields consistently and retain unknown fields.
func normalizeCIFields[T any](fields map[string]T) {
	for _, alias := range [][2]string{
		{"patch_set_biz_id", "patchSetBizId"}, {"patchset_biz_id", "patchSetBizId"},
		{"check_list", "checkList"}, {"check_runs", "checkRuns"},
		{"check_stat_info", "checkStatInfo"}, {"commit_statuses", "commitStatuses"},
		{"display_type", "displayType"}, {"item_count", "itemCount"},
		{"task_name", "taskName"}, {"build_id", "buildId"}, {"build_url", "buildUrl"},
		{"pipeline_id", "pipelineId"}, {"ci_test_check_type", "ciTestCheckType"},
		{"blocker_count", "blockerCount"}, {"critical_count", "criticalCount"}, {"major_count", "majorCount"},
		{"gate_list", "gateList"}, {"code_review_method", "codeReviewMethod"}, {"scan_method", "scanMethod"},
		{"target_url", "targetUrl"}, {"project_id", "projectId"},
		{"created_at", "createdAt"}, {"updated_at", "updatedAt"}, {"consume_time", "consumeTime"},
		{"trigger_user", "triggerUser"},
		{"grouped_check_runs", "groupedCheckRuns"}, {"tiled_check_runs", "tiledCheckRuns"},
		{"error_count", "errorCount"}, {"failure_count", "failureCount"}, {"in_progress_count", "inProgressCount"},
		{"running_count", "runningCount"}, {"success_count", "successCount"},
	} {
		if value, exists := fields[alias[0]]; exists {
			if _, canonical := fields[alias[1]]; !canonical {
				fields[alias[1]] = value
			}
			delete(fields, alias[0])
		}
	}
}

func mergeability(m *MergeRequest) (*bool, []string) {
	var reasons []string
	state := strings.ToUpper(m.State)
	conflict := ""
	if m.ConflictCheckStatus != nil {
		conflict = strings.ToUpper(*m.ConflictCheckStatus)
	}
	if state == "CLOSED" || state == "MERGED" {
		reasons = append(reasons, "MR is "+state)
	}
	if m.ServerMergeable != nil && !*m.ServerMergeable {
		reasons = append(reasons, "server reports not mergeable")
	}
	if m.AllRequirementsPass != nil && !*m.AllRequirementsPass {
		reasons = append(reasons, "merge requirements have not passed")
	}
	if m.HasConflicts != nil && *m.HasConflicts {
		reasons = append(reasons, "merge conflicts")
	}
	if len(reasons) > 0 {
		return BoolPtr(false), reasons
	}
	if conflict == "CHECKING" || conflict == "FAILED" {
		return nil, []string{"conflict check: " + conflict}
	}
	if m.ServerMergeable != nil && *m.ServerMergeable {
		return BoolPtr(true), []string{"server reports mergeable"}
	}
	if state == "TO_BE_MERGED" && m.AllRequirementsPass != nil && *m.AllRequirementsPass && m.HasConflicts != nil && !*m.HasConflicts {
		return BoolPtr(true), []string{"merge requirements passed; no merge conflicts"}
	}
	return nil, []string{"merge conditions are not fully confirmed"}
}
