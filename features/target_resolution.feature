Feature: Target Resolution and Probing Strategy
  As a system monitoring service
  I want to automatically resolve and probe IP addresses and domains
  So that I can monitor endpoints without complex configuration

  Background:
    Given the monitoring system is initialized

  Scenario: Bare IP address defaults to HTTPS protocol
    When a target is configured with address "8.8.8.8"
    Then the inferred protocol should be "https"
    And the inferred port should be 443

  Scenario: HTTP URL uses HTTP protocol and port 80
    When a target is configured with address "http://example.com"
    Then the inferred protocol should be "http"
    And the inferred port should be 80

  Scenario: HTTPS URL uses HTTPS protocol and port 443
    When a target is configured with address "https://example.com"
    Then the inferred protocol should be "https"
    And the inferred port should be 443

  Scenario: TCP protocol with explicit port
    When a target is configured with address "127.0.0.1" protocol "tcp" port 5432
    Then the inferred protocol should be "tcp"
    And the inferred port should be 5432

  Scenario: Domain-based HTTPS probe succeeds
    Given a test HTTP server returns status 200
    When the prober checks the target via the test server
    Then the probe result should be successful
    And the status code should be 200

  Scenario: HTTP probe with unexpected status fails
    Given a test HTTP server returns status 500
    When the prober checks the target via the test server
    Then the probe result should not be successful
    And the error should mention "unexpected status"

  Scenario: Body content validation
    Given a test HTTP server returns status 200 with body "status:ok"
    When the prober checks the target with body_match "status:ok"
    Then the probe result should be successful
    And the body should contain "status:ok"

  Scenario: Body content mismatch fails
    Given a test HTTP server returns status 200 with body "service degraded"
    When the prober checks the target with body_match "status:ok"
    Then the probe result should not be successful
    And the error should mention "body mismatch"
