package main

import (
	"context"
	"log"

	smsprovider "github.com/gtkit/smsx"
	aliyunprovider "github.com/gtkit/smsx/providers/aliyun"
	tencentprovider "github.com/gtkit/smsx/providers/tencent"
)

func main() {
	if err := smsprovider.RegisterProvider("aliyun", aliyunprovider.Builder{}); err != nil {
		log.Fatal(err)
	}
	if err := smsprovider.RegisterProvider("tencent", tencentprovider.Builder{}); err != nil {
		log.Fatal(err)
	}

	router, err := smsprovider.NewRouter(smsprovider.Config{
		Default: "primary",
		Providers: map[string]smsprovider.ProviderConfig{
			"primary": {
				Driver: "aliyun",
				Config: aliyunprovider.Config{
					AccessKeyID:     "aliyun-access-key-id",
					AccessKeySecret: "aliyun-access-key-secret",
					RegionID:        "cn-hangzhou",
					DefaultSignName: "ACME",
					Templates: map[string]aliyunprovider.Template{
						"login_code": {Code: "SMS_123456"},
					},
				},
			},
			"backup": {
				Driver: "tencent",
				Config: tencentprovider.Config{
					SecretID:        "tencent-secret-id",
					SecretKey:       "tencent-secret-key",
					Region:          "ap-guangzhou",
					SDKAppID:        "1400000000",
					DefaultSignName: "ACME",
					Templates: map[string]tencentprovider.Template{
						"login_code": {
							ID:         "123456",
							ParamOrder: []string{"code"},
						},
					},
				},
			},
		},
	})
	if err != nil {
		log.Fatal(err)
	}

	if err := router.Send(context.Background(), "primary", "13800000000", "login_code", map[string]string{"code": "123456"}); err != nil {
		log.Printf("primary route send failed: %v", err)
	}
}
