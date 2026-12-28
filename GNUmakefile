default: fmt lint install generate

build:
	go build -v ./...

install: build
	go install -v ./...

lint:
	golangci-lint run

generate:
	cd tools; go generate ./...

fmt:
	gofmt -s -w -e .

test:
	go test -v -cover -timeout=120s -parallel=10 ./...

testacc:
	TF_ACC=1 go test -v -cover -timeout 120m ./...

# --- Pulumi bridge (provider/) ---
# Not part of `default`/CI: local-only, see README's Pulumi support section.
# provider/ is its own Go module (pulumi-terraform-bridge pulls in a very
# large dependency graph); keeping it out of the root module avoids that
# weight for anyone just building/testing the Terraform provider.
pulumi-build:
	cd provider && go build -o bin/pulumi-resource-workshop ./cmd/pulumi-resource-workshop
	cd provider && go build -o bin/pulumi-tfgen-workshop ./cmd/pulumi-tfgen-workshop

# tfgen resolves "provider/cmd/pulumi-resource-workshop/schema.json" relative
# to the current directory, so these must run from the repo root, not provider/.
pulumi-schema: pulumi-build
	./provider/bin/pulumi-tfgen-workshop schema --out provider/cmd/pulumi-resource-workshop

pulumi-sdk-nodejs: pulumi-schema
	./provider/bin/pulumi-tfgen-workshop nodejs --out sdk/nodejs

.PHONY: fmt lint test testacc build install generate pulumi-build pulumi-schema pulumi-sdk-nodejs
