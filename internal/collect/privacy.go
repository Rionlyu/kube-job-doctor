package collect

import (
	"net"
	"strconv"
	"strings"
	"unicode"

	snapshotio "github.com/Rionlyu/kube-job-doctor/internal/snapshot"
	kubevalidation "k8s.io/apimachinery/pkg/util/validation"
)

// sanitizeFreeText preserves ordinary diagnostic text but replaces messages
// that contain recognizable high-risk data with a stable, non-reversible
// marker. Callers use the returned boolean where the public contract has an
// explicit redaction field.
func sanitizeFreeText(message string, forceRedaction bool) (string, bool) {
	if message == "" {
		return "", false
	}
	if forceRedaction || containsHighRiskFreeText(message) {
		return snapshotio.RedactEventMessage(message), true
	}
	return message, false
}

func sanitizeControllerMessage(message string) string {
	sanitized, _ := sanitizeFreeText(message, false)
	return sanitized
}

func redactFreeText(message string) string {
	sanitized, _ := sanitizeFreeText(message, true)
	return sanitized
}

func containsHighRiskFreeText(message string) bool {
	messageForInspection := maskDiagnosticResourceReferences(message)
	lower := strings.ToLower(messageForInspection)
	for _, marker := range []string{
		// Secret and ConfigMap references or contents.
		"secret", "configmap", "config-map", "config map",
		// Credentials and common serialized credential forms.
		"password", "passwd", "credential", "authorization", "bearer ",
		"access token", "access-token", "access_token", "refresh token",
		"refresh-token", "refresh_token", "serviceaccount token",
		"service account token", "api key", "api-key", "api_key", "apikey",
		"client secret", "client-secret", "client_secret", "private key",
		"token=", "token:", "auth=", "basic ", "dockerconfigjson", "stringdata",
		"begin rsa private key", "begin ec private key", "begin private key",
		"github_pat_", "ghp_", "gho_", "ghu_", "ghs_", "ghr_", "xoxb-", "xoxp-",
		// API endpoints and other URLs that may embed credentials or private
		// infrastructure identities.
		"://", "api server", "api-server", "api_server", "apiserver",
		"kubernetes.default.svc",
		// Image-pull text routinely embeds the complete registry/repository
		// reference, including private registry hostnames.
		"image", "registry", "failed to pull", "pull access denied",
		"back-off pulling", "backoff pulling", "pulling from", "manifest unknown",
		"repository does not exist", "@sha256:",
	} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	if containsCredentialLabelWithValue(messageForInspection) {
		return true
	}

	for _, token := range privacyTokens(messageForInspection) {
		if isNetworkAddress(token) || resemblesEndpointDNSName(messageForInspection, token) ||
			resemblesCredential(token) || resemblesImageReference(token) {
			return true
		}
	}
	return false
}

func maskDiagnosticResourceReferences(message string) string {
	masked := message
	for _, token := range privacyTokens(message) {
		if !isDiagnosticResourceReference(message, token) {
			continue
		}
		masked = strings.ReplaceAll(masked, token, strings.Repeat("x", len(token)))
	}
	return masked
}

func containsCredentialLabelWithValue(message string) bool {
	for start := 0; start < len(message); {
		for start < len(message) && !isCredentialLabelCharacter(message[start]) {
			start++
		}
		end := start
		for end < len(message) && isCredentialLabelCharacter(message[end]) {
			end++
		}
		if start == end {
			break
		}
		label := normalizeCredentialLabel(message[start:end])
		if isCredentialLabel(label) && hasFollowingCredentialValue(message[end:]) {
			return true
		}
		start = end
	}
	return false
}

func isCredentialLabelCharacter(char byte) bool {
	return (char >= 'a' && char <= 'z') ||
		(char >= 'A' && char <= 'Z') ||
		(char >= '0' && char <= '9') ||
		char == '-' || char == '_'
}

func normalizeCredentialLabel(label string) string {
	label = strings.ToLower(label)
	label = strings.ReplaceAll(label, "-", "")
	return strings.ReplaceAll(label, "_", "")
}

func isCredentialLabel(label string) bool {
	switch label {
	case "token", "accesstoken", "authtoken", "bearertoken", "idtoken", "refreshtoken",
		"serviceaccounttoken", "sessiontoken":
		return true
	default:
		return false
	}
}

func hasFollowingCredentialValue(value string) bool {
	consumedSeparator := false
	for len(value) != 0 {
		char := value[0]
		switch {
		case unicode.IsSpace(rune(char)):
			consumedSeparator = true
			value = value[1:]
		case strings.ContainsRune(`"'=:`, rune(char)):
			consumedSeparator = true
			value = value[1:]
		default:
			return consumedSeparator && char != ',' && char != '}' && char != ']'
		}
	}
	return false
}

func resemblesEndpointDNSName(message, token string) bool {
	candidate := strings.Trim(token, `"'()[]{}<>,;.`)
	if index := strings.LastIndexByte(candidate, '='); index >= 0 {
		candidate = candidate[index+1:]
	}
	if strings.ContainsAny(candidate, "/:@") || !strings.Contains(candidate, ".") {
		return false
	}
	labels := strings.Split(candidate, ".")
	if len(labels) < 2 || labels[len(labels)-1] == "" || isASCIIDigits(labels[len(labels)-1]) {
		return false
	}
	for _, label := range labels {
		if label == "" || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, char := range label {
			if (char >= 'a' && char <= 'z') ||
				(char >= 'A' && char <= 'Z') ||
				(char >= '0' && char <= '9') || char == '-' {
				continue
			}
			return false
		}
	}
	lowerCandidate := strings.ToLower(candidate)
	if strings.HasPrefix(lowerCandidate, "api.") ||
		strings.HasPrefix(lowerCandidate, "kube-apiserver.") ||
		strings.HasPrefix(lowerCandidate, "kubernetes.") {
		return true
	}
	lowerMessage := strings.ToLower(message)
	for _, context := range []string{
		"address", "connect", "dial ", "endpoint", "host ", "request to", "server", "upstream",
	} {
		if strings.Contains(lowerMessage, context) {
			return true
		}
	}
	return false
}

func privacyTokens(value string) []string {
	return strings.FieldsFunc(value, func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune(`"'(){}<>,;`, r)
	})
}

func isNetworkAddress(token string) bool {
	candidate := strings.Trim(token, `"'()[]{}<>,;`)
	candidate = strings.TrimSuffix(strings.TrimSuffix(candidate, "."), ":")
	if index := strings.LastIndexByte(candidate, '='); index >= 0 {
		candidate = candidate[index+1:]
	}
	if net.ParseIP(strings.Trim(candidate, "[]")) != nil {
		return true
	}

	host, port, err := net.SplitHostPort(candidate)
	if err != nil {
		return false
	}
	portNumber, err := strconv.ParseUint(port, 10, 16)
	if err != nil {
		return false
	}
	host = strings.Trim(host, "[]")
	return net.ParseIP(host) != nil ||
		strings.EqualFold(host, "localhost") ||
		strings.Contains(host, ".") ||
		portNumber >= 80
}

func resemblesCredential(token string) bool {
	candidate := strings.Trim(token, `"'()[]{}<>,;.`)
	upper := strings.ToUpper(candidate)
	if len(upper) == 20 && strings.HasPrefix(upper, "AKIA") && isASCIIAlphaNumeric(upper) {
		return true
	}
	if len(candidate) >= 24 && strings.HasPrefix(candidate, "eyJ") && strings.Count(candidate, ".") == 2 {
		return isJWTCharacters(candidate)
	}
	return false
}

func resemblesImageReference(token string) bool {
	candidate := strings.Trim(token, `"'()[]{}<>,;.`)
	lastSlash := strings.LastIndexByte(candidate, '/')
	if lastSlash < 0 {
		return false
	}
	firstComponent := candidate[:strings.IndexByte(candidate, '/')]
	if strings.Contains(firstComponent, ".") ||
		strings.Contains(firstComponent, ":") ||
		strings.EqualFold(firstComponent, "localhost") ||
		(firstComponent != "" && strings.Count(candidate, "/") > 1) {
		return true
	}
	return strings.LastIndexByte(candidate, ':') > lastSlash
}

func isDiagnosticResourceReference(message, token string) bool {
	lowerMessage := strings.ToLower(message)
	lowerToken := strings.ToLower(strings.TrimRight(strings.Trim(token, `"'()[]{}<>,;`), ".:!?"))
	if !isDiagnosticResourceName(lowerToken) {
		return false
	}
	for _, prefix := range []string{
		"insufficient " + lowerToken,
		"insufficient unused quota for " + lowerToken,
		"insufficient quota for " + lowerToken,
	} {
		if strings.Contains(lowerMessage, prefix) {
			return true
		}
	}
	return strings.Contains(lowerMessage, "resource "+lowerToken+" unavailable in clusterqueue")
}

func isDiagnosticResourceName(value string) bool {
	if value == "cpu" || value == "memory" || value == "ephemeral-storage" ||
		value == "storage" || strings.HasPrefix(value, "hugepages-") {
		return true
	}
	if strings.Count(value, "/") != 1 {
		return false
	}
	return len(kubevalidation.IsQualifiedName(value)) == 0
}

func isASCIIAlphaNumeric(value string) bool {
	for _, char := range value {
		if (char >= 'a' && char <= 'z') ||
			(char >= 'A' && char <= 'Z') ||
			(char >= '0' && char <= '9') {
			continue
		}
		return false
	}
	return true
}

func isASCIIDigits(value string) bool {
	if value == "" {
		return false
	}
	for _, char := range value {
		if char < '0' || char > '9' {
			return false
		}
	}
	return true
}

func isJWTCharacters(value string) bool {
	for _, char := range value {
		if (char >= 'a' && char <= 'z') ||
			(char >= 'A' && char <= 'Z') ||
			(char >= '0' && char <= '9') ||
			char == '-' || char == '_' || char == '.' {
			continue
		}
		return false
	}
	return true
}

func sanitizeNodeLabelValue(key, value string) string {
	if !isHostnameLabelKey(key) {
		return value
	}
	return snapshotio.RedactEventMessage(value)
}

func isHostnameLabelKey(key string) bool {
	key = strings.ToLower(key)
	return key == "hostname" || strings.HasSuffix(key, "/hostname")
}
