module github.com/gtkit/smsx/providers/tencent

go 1.26

require (
	github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common v1.3.80
	github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/sms v1.3.80
	github.com/gtkit/smsx v1.4.3
)

replace github.com/gtkit/smsx => ../..
