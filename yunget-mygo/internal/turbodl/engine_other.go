//go:build !windows && !android

package turbodl

func Open(opts EngineOptions) (Engine, error) {
	return newFallbackEngine(opts, "纯 Go 多连接引擎（零 JVM）"), nil
}
