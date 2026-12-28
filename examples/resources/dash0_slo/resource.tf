resource "dash0_slo" "checkout_availability" {
  dataset  = "default"
  slo_yaml = file("${path.module}/slo.yaml")
}

# Inline OpenSLO v1 document. Dash0 supports a constrained subset of OpenSLO:
# a single objective, an inline `ratioMetric` or `thresholdMetric` indicator,
# `Occurrences` or `Timeslices` budgeting, and a rolling 28d (4w) window.
#
# `dash0.com/enable-default-check-rules: "false"` turns off the SLO's built-in
# burn-rate check rule, and `"true"` turns it on. Without the annotation, a new
# SLO gets the check rule and an update keeps its current state.
resource "dash0_slo" "checkout_latency" {
  dataset = "default"

  slo_yaml = <<-YAML
apiVersion: openslo.com/v1
kind: SLO
metadata:
  name: checkout-latency
  annotations:
    dash0.com/display-name: Checkout latency
    dash0.com/enabled: "true"
    dash0.com/enable-default-check-rules: "false"
spec:
  description: 99 percent of checkout HTTP requests complete under 500ms over a rolling 28-day window.
  service: checkout
  budgetingMethod: Occurrences
  timeWindow:
    - duration: 28d
      isRolling: true
  indicator:
    metadata:
      name: checkout-latency-ratio
    spec:
      ratioMetric:
        counter: true
        good:
          metricSource:
            type: Prometheus
            spec:
              query: 'http_server_request_duration_seconds_bucket{service_name="checkout",le="0.5"}'
        total:
          metricSource:
            type: Prometheus
            spec:
              query: 'http_server_request_duration_seconds_count{service_name="checkout"}'
  objectives:
    - displayName: 99% under 500ms
      target: 0.99
YAML
}

resource "dash0_slo" "checkout_p99_latency_minutes" {
  dataset = "default"

  slo_yaml = <<-YAML
apiVersion: openslo.com/v1
kind: SLO
metadata:
  name: checkout-p99-latency-minutes
  annotations:
    dash0.com/display-name: Checkout p99 latency by minute
spec:
  description: The p99 latency of checkout HTTP requests stays at or under 500 ms in 99 percent of minutes over a rolling 28-day window.
  service: checkout
  budgetingMethod: Timeslices
  timeWindow:
    - duration: 28d
      isRolling: true
  indicator:
    metadata:
      name: checkout-p99-latency-ms
    spec:
      thresholdMetric:
        metricSource:
          type: Prometheus
          spec:
            query: 'histogram_quantile(0.99, sum(rate({otel_metric_name="http.server.request.duration", service_name="checkout"}[1m]))) * 1000'
  objectives:
    - displayName: p99 at most 500 ms in 99% of minutes
      target: 0.99
      op: lte
      value: 500
YAML
}

# A ratio SLO with `Timeslices` budgeting judges each minute by its share of
# good events. A minute is good when that share is at least `timeSliceTarget`.
resource "dash0_slo" "checkout_availability_minutes" {
  dataset = "default"

  slo_yaml = <<-YAML
apiVersion: openslo.com/v1
kind: SLO
metadata:
  name: checkout-availability-minutes
  annotations:
    dash0.com/display-name: Checkout availability by minute
spec:
  description: At least 95 percent of checkout requests succeed in 99 percent of minutes over a rolling 28-day window.
  service: checkout
  budgetingMethod: Timeslices
  timeWindow:
    - duration: 28d
      isRolling: true
  indicator:
    metadata:
      name: checkout-success-ratio-by-minute
    spec:
      ratioMetric:
        counter: true
        good:
          metricSource:
            type: Prometheus
            spec:
              query: '{otel_metric_name="dash0.spans", service_name="checkout", otel_span_kind="SERVER", otel_span_status_code!="ERROR"}'
        total:
          metricSource:
            type: Prometheus
            spec:
              query: '{otel_metric_name="dash0.spans", service_name="checkout", otel_span_kind="SERVER"}'
  objectives:
    - displayName: 95% success in 99% of minutes
      target: 0.99
      timeSliceTarget: 0.95
YAML
}
