package policies

import "testing"

func BenchmarkAddQuotaPolicy(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if AddQuotaPolicy("Quota-1", "", "request.header.allow", "100",
			"request.header.interval", "1", "request.header.unit", "minute",
			"request.header.id", "client_id") == "" {
			b.Fatal("empty policy")
		}
	}
}

func BenchmarkAddCORSPolicy(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if AddCORSPolicy() == "" {
			b.Fatal("empty policy")
		}
	}
}

func BenchmarkAddVerifyApiKeyPolicy(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if AddVerifyApiKeyPolicy("header", "Verify-API-Key-1", "x-api-key") == "" {
			b.Fatal("empty policy")
		}
	}
}
