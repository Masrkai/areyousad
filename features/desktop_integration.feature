Feature: Desktop Integration and Notifications
  As a desktop user
  I want to receive native notifications on state changes
  So that I am aware of service outages without a GUI dependency

  Background:
    Given the monitoring system is initialized

  Scenario: Desktop notification sent on target DOWN
    Given a target "api" transitions to "DOWN"
    When the alert manager dispatches the notification
    Then a desktop notification should be sent with urgency "critical"
    And the notification message should contain "api"
    And the notification message should contain "DOWN"

  Scenario: Desktop notification sent on target UP (recovery)
    Given a target "api" transitions to "UP"
    When the alert manager dispatches the notification
    Then a desktop notification should be sent with urgency "normal"
    And the notification message should contain "api"
    And the notification message should contain "UP"

  Scenario: Alert cooldown prevents duplicate notifications
    Given a target "api" transitions to "DOWN"
    When the alert manager dispatches the notification
    And the alert manager dispatches the notification again
    Then only 1 notification should be sent for "api" with state "DOWN"

  Scenario: Waybar status file written on state change
    Given targets with states "UP" and "DOWN"
    When the waybar status is written
    Then the status file should contain "UP:1 DOWN:1"
    And the status file should have class "down"
