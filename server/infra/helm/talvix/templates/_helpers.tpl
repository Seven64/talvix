{{- define "talvix.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end -}}

{{- define "talvix.fullname" -}}
{{- printf "%s-%s" .Release.Name (include "talvix.name" .) | trunc 63 | trimSuffix "-" }}
{{- end -}}
