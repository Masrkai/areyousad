Feature: State Machine Hysteresis
  As a monitoring system
  I want to use hysteresis to prevent alert flapping
  So that I only alert on sustained outages

  Background:
    Given the monitoring system is initialized
    And a state machine with up-to-down threshold 3 and down-to-up threshold 2

  Scenario: Target transitions to DOWN after 3 consecutive failures
    Given a target "api" starts in UNKNOWN state
    When the target reports failure 1 time
    And the target reports failure 1 time
    And the target reports failure 1 time
    Then the target state should be "DOWN"
    And a state change to "DOWN" should be recorded

  Scenario: Target does not flap on single failure
    Given a target "api" is in "UP" state
    When the target reports failure 1 time
    Then the target state should remain "UP"
    And no state change should be recorded

  Scenario: Target recovers after 2 consecutive successes
    Given a target "api" is in "DOWN" state
    When the target reports success 1 time
    And the target reports success 1 time
    Then the target state should be "UP"
    And a state change to "UP" should be recorded

  Scenario: Recovery resets failure counter
    Given a target "api" is in "UP" state
    When the target reports failure 1 time
    And the target reports success 1 time
    Then the target state should remain "UP"
    And no state change should be recorded
