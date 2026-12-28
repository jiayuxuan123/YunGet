//go:build !purehost

package provider

// PureHostBuild is false in standard builds where built-in cloud providers may register.
const PureHostBuild = false
