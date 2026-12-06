package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
)

func decodeContactSubmission(r *http.Request) (contactSubmission, error) {
	var submission contactSubmission
	if strings.Contains(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
		body, err := io.ReadAll(io.LimitReader(r.Body, 256*1024+1))
		if err != nil || len(body) > 256*1024 {
			return submission, fmt.Errorf("request body exceeds the limit")
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(body, &fields); err != nil {
			return submission, err
		}
		decoder := json.NewDecoder(bytes.NewReader(body))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&submission); err != nil {
			return submission, err
		}
		for key := range fields {
			if !contactFieldAllowed(submission, key, false) {
				return submission, fmt.Errorf("unknown contact field")
			}
		}
		return submission, nil
	}
	if err := r.ParseForm(); err != nil {
		return submission, err
	}
	submission.Type = r.Form.Get("type")
	submission.SecurityID = r.Form.Get("security_id")
	for key := range r.Form {
		if !contactFieldAllowed(submission, key, true) {
			return submission, fmt.Errorf("unknown contact field")
		}
	}
	data, err := json.Marshal(map[string]string{"name": r.Form.Get("name"), "email": r.Form.Get("email"), "type": r.Form.Get("type"), "subject": r.Form.Get("subject"), "message": r.Form.Get("message"), "reported_url": r.Form.Get("reported_url"), "copyrighted_work": r.Form.Get("copyrighted_work"), "request_kind": r.Form.Get("request_kind"), "reason": r.Form.Get("reason"), "signature": r.Form.Get("signature"), "security_id": r.Form.Get("security_id"), "form_token": r.Form.Get("form_token"), "review_token": r.Form.Get("review_token"), "captcha_id": r.Form.Get("captcha_id"), "captcha": r.Form.Get("captcha"), "captcha_answer": r.Form.Get("captcha_answer"), "captcha_response": r.Form.Get("captcha_response"), "g-recaptcha-response": r.Form.Get("g-recaptcha-response"), "h-captcha-response": r.Form.Get("h-captcha-response"), "website": r.Form.Get("website"), "step": r.Form.Get("step"), "researcher_gpg": r.Form.Get("researcher_gpg"), "component": r.Form.Get("component"), "component_other": r.Form.Get("component_other"), "severity": r.Form.Get("severity"), "summary": r.Form.Get("summary"), "steps_to_reproduce": r.Form.Get("steps_to_reproduce"), "impact": r.Form.Get("impact"), "suggested_fix": r.Form.Get("suggested_fix"), "credit_preference": r.Form.Get("credit_preference"), "credit_handle": r.Form.Get("credit_handle")})
	if err != nil {
		return submission, err
	}
	if err := json.Unmarshal(data, &submission); err != nil {
		return submission, err
	}
	submission.GoodFaith = r.Form.Get("good_faith") == "on" || r.Form.Get("good_faith") == "true"
	submission.Accuracy = r.Form.Get("accuracy") == "on" || r.Form.Get("accuracy") == "true"
	submission.Confirmed = r.Form.Get("confirmed") == "on" || r.Form.Get("confirmed") == "true"
	submission.CVERequested = r.Form.Get("cve_requested") == "on" || r.Form.Get("cve_requested") == "true"
	submission.CoordinatedAgree = r.Form.Get("coordinated_agreement") == "on" || r.Form.Get("coordinated_agreement") == "true"
	if value := r.Form.Get("disclosure_days"); value != "" {
		submission.DisclosureDays, _ = strconv.Atoi(value)
	}
	return submission, nil
}

func contactFieldAllowed(s contactSubmission, name string, htmlForm bool) bool {
	allowed := map[string]bool{
		"name": true, "email": true, "form_token": true, "step": true, "review_token": true,
		"captcha_id": true, "captcha": true, "captcha_answer": true, "captcha_response": true,
		"g-recaptcha-response": true, "h-captcha-response": true,
		"security_id": true, "confirmed": true,
	}
	if htmlForm {
		allowed["submit_id"] = true
		allowed["website"] = true
		allowed["csrf_token"] = true
	} else {
		delete(allowed, "captcha")
		delete(allowed, "g-recaptcha-response")
		delete(allowed, "h-captcha-response")
	}
	if s.SecurityID != "" {
		for _, field := range []string{"researcher_gpg", "component", "component_other", "reported_url", "severity", "summary", "steps_to_reproduce", "impact", "suggested_fix", "cve_requested", "disclosure_days", "credit_preference", "credit_handle", "coordinated_agreement"} {
			allowed[field] = true
		}
	} else {
		for _, field := range []string{"type", "subject", "message"} {
			allowed[field] = true
		}
		switch s.Type {
		case "abuse":
			allowed["reported_url"], allowed["reason"] = true, true
		case "dmca":
			for _, field := range []string{"reported_url", "copyrighted_work", "good_faith", "accuracy", "signature"} {
				allowed[field] = true
			}
		case "privacy":
			allowed["request_kind"] = true
		}
	}
	return allowed[name]
}

func cleanContactHeader(value string) string {
	return strings.Join(strings.Fields(strings.NewReplacer("\r", " ", "\n", " ").Replace(value)), " ")
}
