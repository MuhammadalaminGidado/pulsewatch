# Build stage: install dependencies and produce a standalone Next.js build.
FROM node:24-alpine AS build
WORKDIR /app
ENV NEXT_TELEMETRY_DISABLED=1

COPY package.json package-lock.json ./
RUN npm ci

COPY . .

# Rewrites are compiled into the build manifest, so the API address must be
# known here. Override with --build-arg when the API lives elsewhere.
ARG PULSEWATCH_API_URL=http://api:8080
ENV PULSEWATCH_API_URL=${PULSEWATCH_API_URL}
RUN npm run build

# Runtime stage: only the standalone server, static assets, and node_modules.
FROM node:24-alpine AS runner
WORKDIR /app
ENV NODE_ENV=production \
    NEXT_TELEMETRY_DISABLED=1 \
    PORT=3000 \
    HOSTNAME=0.0.0.0

COPY --from=build /app/.next/standalone ./
COPY --from=build /app/.next/static ./.next/static

EXPOSE 3000
CMD ["node", "server.js"]
