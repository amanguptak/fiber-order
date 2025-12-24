# Create directories if they don't exist
New-Item -ItemType Directory -Force -Path "internal/pb/themes"
New-Item -ItemType Directory -Force -Path "internal/pb/orders"

# Generate Themes
# Note: PowerShell linter may show warnings for external command arguments, but the script is correct
protoc --proto_path=proto `
       --go_out=internal/pb `
       --go_opt=paths=source_relative `
       --go-grpc_out=internal/pb `
       --go-grpc_opt=paths=source_relative `
       proto/themes/v1/themes.proto

# Generate Orders
protoc --proto_path=proto `
       --go_out=internal/pb `
       --go_opt=paths=source_relative `
       --go-grpc_out=internal/pb `
       --go-grpc_opt=paths=source_relative `
       proto/orders/v1/orders.proto

Write-Host "✅ Proto generation successful!" -ForegroundColor Green