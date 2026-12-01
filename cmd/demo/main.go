package main

import (
	"context"
	"fmt"
	"os"

	smsprovider "github.com/gtkit/smsx"
	aliyunprovider "github.com/gtkit/smsx/providers/aliyun"
	tencentprovider "github.com/gtkit/smsx/providers/tencent"
)

func main() {
	if err := sendDemo(); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func sendDemo() error {
	if err := smsprovider.RegisterProvider("aliyun", aliyunprovider.Builder{}); err != nil {
		return err
	}
	if err := smsprovider.RegisterProvider("tencent", tencentprovider.Builder{}); err != nil {
		return err
	}

	router, err := smsprovider.NewRouter(smsprovider.Config{
		Default: "primary",
		Providers: map[string]smsprovider.ProviderConfig{
			"primary": {
				Driver: "aliyun",
				Config: aliyunprovider.Config{
					AccessKeyID:     os.Getenv("ALIYUN_ACCESS_KEY_ID"),
					AccessKeySecret: os.Getenv("ALIYUN_ACCESS_KEY_SECRET"),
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
					SecretID:        os.Getenv("TENCENTCLOUD_SECRET_ID"),
					SecretKey:       os.Getenv("TENCENTCLOUD_SECRET_KEY"),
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
		return err
	}

	return router.Send(context.Background(), "primary", "13800000000", "login_code", map[string]string{"code": "123456"})
}
