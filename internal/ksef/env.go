package ksef

type Env string

const (
	EnvTest Env = "test"
	EnvDemo Env = "demo"
	EnvProd Env = "prod"
)

func (e Env) BaseURL() string {
	switch e {
	case EnvDemo:
		return "https://api-demo.ksef.mf.gov.pl/v2"
	case EnvProd:
		return "https://api.ksef.mf.gov.pl/v2"
	default:
		return "https://api-test.ksef.mf.gov.pl/v2"
	}
}

func ParseEnv(s string) Env {
	switch s {
	case "demo":
		return EnvDemo
	case "prod":
		return EnvProd
	default:
		return EnvTest
	}
}
