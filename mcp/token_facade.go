package mcp

import "TNexus/mcp/token"

type (
	Token           = token.Token
	IssuedToken     = token.IssuedToken
	IssueOpts       = token.IssueOpts
	UpdateTokenOpts = token.UpdateTokenOpts
	TokenStore      = token.TokenStore
)

func loadTokens() *TokenStore { return token.Load() }
