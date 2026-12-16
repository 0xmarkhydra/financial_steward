# Keep the legacy UI as an explicitly scoped compatibility route.
FROM node:22-alpine AS legacy
WORKDIR /app
COPY package*.json ./
RUN npm ci --no-audit --no-fund
COPY . .
ARG VITE_API_URL=https://api-quan-gia.codelocal.cloud
ARG API_URL
ENV VITE_LEGACY_WEB=true
RUN VITE_API_URL="${API_URL:-$VITE_API_URL}" npm run build

FROM debian:bookworm-slim AS flutter
ARG FLUTTER_VERSION=3.41.2
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates curl git unzip xz-utils zip libglu1-mesa && rm -rf /var/lib/apt/lists/*
RUN git clone --depth 1 --branch "$FLUTTER_VERSION" https://github.com/flutter/flutter.git /opt/flutter
ENV PATH="/opt/flutter/bin:$PATH"
ENV CI=true
RUN flutter config --no-analytics && flutter precache --web
WORKDIR /app/mobile
COPY mobile/pubspec.yaml mobile/pubspec.lock ./
RUN flutter pub get
COPY mobile/ ./
ARG VITE_API_URL=https://api-quan-gia.codelocal.cloud
ARG API_URL
RUN set -eu; endpoint="${API_URL:-$VITE_API_URL}"; case "$endpoint" in https://*) ;; *) echo 'HTTPS API_URL required'; exit 1;; esac; flutter build web --release --no-web-resources-cdn --dart-define="API_URL=$endpoint"

# Cloudflare can keep stable JS and font URLs fresh for hours on iOS.
RUN set -eu; cd build/web; \
    rev=$(sha256sum main.dart.js flutter_bootstrap.js retire-legacy-worker.js assets/fonts/MaterialIcons-Regular.otf | sha256sum | cut -c1-16); \
    mkdir "$rev"; ln -s ../assets "$rev/assets"; \
    sed -i "s/flutter_bootstrap.js/flutter_bootstrap.js?v=$rev/;s/retire-legacy-worker.js/retire-legacy-worker.js?v=$rev/" index.html; \
    sed -i "s/main\\.dart\\.js/main.dart.js?v=$rev/g;s|_flutter.loader.load({|_flutter.loader.load({config:{assetBase:'/$rev/'},|" flutter_bootstrap.js; \
    grep -Fq "main.dart.js?v=$rev" flutter_bootstrap.js; grep -Fq "assetBase:'/$rev/'" flutter_bootstrap.js

FROM nginx:1.27-alpine
COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=flutter /app/mobile/build/web/ /usr/share/nginx/html/
COPY --from=legacy /app/node_modules/pdfjs-dist/legacy/build/pdf.min.mjs /app/node_modules/pdfjs-dist/legacy/build/pdf.worker.min.mjs /app/node_modules/tesseract.js/dist/tesseract.min.js /app/node_modules/tesseract.js/dist/worker.min.js /app/node_modules/tesseract.js-core/tesseract-core-lstm.wasm.js /app/node_modules/@tesseract.js-data/vie/4.0.0_best_int/vie.traineddata.gz /usr/share/nginx/html/readers/
COPY --from=legacy /app/dist/ /usr/share/nginx/html/legacy/
COPY mobile/web/sw.js /usr/share/nginx/html/sw.js
COPY public/manifest.webmanifest /usr/share/nginx/html/manifest.webmanifest
COPY public/icons/ /usr/share/nginx/html/icons/
COPY public/apple-touch-icon.png /usr/share/nginx/html/apple-touch-icon.png
EXPOSE 8080
