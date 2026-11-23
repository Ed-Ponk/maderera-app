# deploy/backup/Dockerfile
# Contenedor para respaldo automatico y cifrado con age de PostgreSQL 16

FROM alpine:3.20

RUN apk add --no-cache \
    postgresql16-client \
    age \
    curl \
    bash \
    rclone \
    tzdata \
    ca-certificates

ENV TZ=America/Lima
RUN cp /usr/share/zoneinfo/$TZ /etc/localtime && echo $TZ > /etc/timezone

WORKDIR /scripts

COPY backup.sh /scripts/backup.sh
RUN chmod +x /scripts/backup.sh

# Cron diario a las 03:00 AM (America/Lima)
RUN echo "0 3 * * * /scripts/backup.sh >> /var/log/cron.log 2>&1" > /etc/crontabs/root

VOLUME ["/backups"]

CMD ["crond", "-f", "-d", "8"]
