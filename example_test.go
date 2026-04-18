package smsprovider_test

import (
	"context"
	"fmt"

	smsprovider "github.com/gtkit/smsx"
)

type exampleBuilder struct{}

func (exampleBuilder) Build(cfg any) (smsprovider.SMSClient, error) {
	return exampleClient{}, nil
}

type exampleClient struct{}

func (exampleClient) Send(ctx context.Context, phone string, templateID string, params map[string]string) error {
	return nil
}

func ExampleNewRouter() {
	if err := smsprovider.RegisterProvider("example-driver", exampleBuilder{}); err != nil {
		fmt.Println(false)
		return
	}

	router, err := smsprovider.NewRouter(smsprovider.Config{
		Default: "primary",
		Providers: map[string]smsprovider.ProviderConfig{
			"primary": {
				Driver: "example-driver",
				Config: struct{}{},
			},
		},
	})
	if err != nil {
		fmt.Println(false)
		return
	}

	err = router.Send(context.Background(), "", "13800000000", "login_code", map[string]string{"code": "123456"})
	fmt.Println(err == nil)
	// Output: true
}
