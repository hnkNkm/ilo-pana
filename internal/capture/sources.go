package capture

// SourceInfo describes a capture source for UIs that let the user pick one,
// so that no front end has to hard-code the list.
type SourceInfo struct {
	Source Source `json:"source"`
	// Label is a short name for menus, e.g. "JSON path".
	Label string `json:"label"`
	// UsesExpression says whether Rule.Expression is used at all.
	UsesExpression bool `json:"usesExpression"`
	// ExpressionHint is placeholder text for the expression field, e.g.
	// "data.token". Empty when the source takes no expression.
	ExpressionHint string `json:"expressionHint"`
	Description    string `json:"description"`
	// CLIName is the source name in the command-line form NAME=SOURCE:EXPR.
	CLIName string `json:"cliName"`
}

// Sources lists every capture source in display order.
func Sources() []SourceInfo {
	return []SourceInfo{
		{SourceJSONPath, "JSON path", true, "data.token", "Value at a JSON path in the response body (a.b, a[0], a[-1], [\"quoted.key\"]). Numbers keep their exact text, strings are unquoted, objects and arrays are compact JSON. With [*] the first match is captured.", "json"},
		{SourceHeader, "Header", true, "ETag", "First value of a response header (case-insensitive name).", "header"},
		{SourceStatus, "Status code", false, "", "The HTTP status code.", "status"},
		{SourceBodyRegex, "Body regex", true, `id=(\d+)`, "Group 1 of a regular expression (Go RE2 syntax) matched against the body, or the whole match when the pattern has no group.", "regex"},
	}
}
