package apiproxydef

import "testing"

func BenchmarkGetAPIProxy(b *testing.B) {
	SetBasePath("/v1/bench")
	SetDescription("benchmark proxy")
	SetRevision("1")
	SetConfigurationVersion()
	AddPolicy("Quota-1")
	AddPolicy("Verify-API-Key-1")
	AddResource("test.js", "jsc")

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := GetAPIProxy(); err != nil {
			b.Fatal(err)
		}
	}
}
