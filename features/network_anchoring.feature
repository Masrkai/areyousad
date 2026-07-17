Feature: Network Anchoring and False-Positive Mitigation
  As a monitoring system
  I want to verify local network connectivity before alerting
  So that I avoid false-positive alerts during local network outages

  Background:
    Given the monitoring system is initialized

  Scenario: Anchor returns true when at least one anchor succeeds
    Given anchor targets include a reachable local server
    When the anchor check is performed
    Then the anchor should report network is up

  Scenario: Anchor returns false when all TCP connects fail and DNS fallback fails
    Given anchor targets are all unreachable
    And DNS resolution is also unavailable
    When the anchor check is performed
    Then the anchor should report network is down

  Scenario: Scheduler skips target checks when anchor is down
    Given the anchor reports network is down
    And a target "api" configured at "https://example.com"
    When the scheduler runs a check cycle
    Then no probe should be executed for "api"
    And a warning about local network should be logged

  Scenario: Scheduler checks target when anchor is up
    Given the anchor reports network is up
    And a target "api" configured at "https://example.com"
    When the scheduler runs a check cycle
    Then a probe should be executed for "api"
