Write-Host "Waiting for Kong to be ready..."
do {
    Start-Sleep -Seconds 2
    $response = try { Invoke-WebRequest -Uri http://localhost:8001/ -UseBasicParsing -ErrorAction SilentlyContinue } catch { $null }
} while ($null -eq $response)

Write-Host "Kong is ready! Configuring..."

# Step 1: Register Fiber app
Write-Host "1. Registering Fiber backend service..."
Invoke-RestMethod -Method Post -Uri http://localhost:8001/services/ `
    -Body @{name = 'fiber-backend'; url = 'http://host.docker.internal:8000' }

# Step 2: Create route
Write-Host "2. Creating API route..."
Invoke-RestMethod -Method Post -Uri http://localhost:8001/services/fiber-backend/routes `
    -Body @{'paths[]' = '/api'; name = 'api-route' }

# Step 3: Enable rate limiting
Write-Host "3. Enabling rate limiting plugin..."
$body = @{
    name   = 'rate-limiting'
    config = @{
        minute = 100
        hour   = 1000
        policy = 'local'
    }
} | ConvertTo-Json

Invoke-RestMethod -Method Post -Uri http://localhost:8001/services/fiber-backend/plugins `
    -Body $body -ContentType 'application/json'

Write-Host "Kong configuration complete!"