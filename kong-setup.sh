#!/bin/bash

echo "Waiting for Kong to be ready..."
until curl -s http://localhost:8001/ > /dev/null; do
  sleep 2
done

echo "Kong is ready! Configuring..."

# Step 1: Register Fiber app as a service
echo "1. Registering Fiber backend service..."
curl -i -X POST http://localhost:8001/services/ \
  --data name=fiber-backend \
  --data url='http://host.docker.internal:8000'

# Step 2: Create route for /api paths
echo "2. Creating API route..."
curl -i -X POST http://localhost:8001/services/fiber-backend/routes \
  --data 'paths[]=/api' \
  --data 'name=api-route'

# Step 3: Enable rate limiting
echo "3. Enabling rate limiting plugin..."
curl -i -X POST http://localhost:8001/services/fiber-backend/plugins \
  --data name=rate-limiting \
  --data config.minute=100 \
  --data config.hour=1000 \
  --data config.policy=redis \
  --data config.redis.host=redis \
  --data config.redis.port=6379

echo "Kong configuration complete!"