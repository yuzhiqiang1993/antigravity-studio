//go:build !windows && !darwin

package host

import "context"

func existsPlatformLocalGeminiAPIKeyCredential(context.Context) (bool, error) {
	return false, nil
}

func deletePlatformLocalGeminiAPIKeyCredential(context.Context) error {
	return nil
}
