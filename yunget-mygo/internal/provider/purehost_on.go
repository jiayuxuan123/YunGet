//go:build purehost

package provider

// PureHostBuild is true when compiled with -tags purehost.
// Built-in cloud provider registrations are skipped so only external plugins run.
const PureHostBuild = true
