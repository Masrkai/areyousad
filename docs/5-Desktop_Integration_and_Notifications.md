
# Desktop Integration and Notification Strategy (Wayland Compatibility)

### Context & Challenge

The transition from X11 to Wayland has fundamentally changed desktop integration. Wayland explicitly rejected the universal System Tray Protocol. Consequently, compositors (Sway, Hyprland, KDE, GNOME) rely on fragmented implementations (e.g., D-Bus `StatusNotifierItem` or XWayland bridges).

For a "Lean & Mean" application, writing custom GUI code or integrating heavy D-Bus libraries to support a system tray icon contradicts the core philosophy of remaining a lightweight, headless CLI daemon.

### Recommended Approach: Native Desktop Notifications

Instead of a persistent tray icon, the application leverages the operating system's native notification daemon. This provides immediate visual feedback without requiring GUI dependencies.

#### Implementation via `notify-send`

The application utilizes `notify-send` (part of `libnotify`, standard on most Linux distributions) to dispatch alerts upon state changes.

* **Target DOWN:**

    ```bash
    notify-send -u critical -i network-error "Down Detector" "google.com is DOWN"
    ```

* **Target UP (Recovery):**

    ```bash
    notify-send -u normal -i network-idle "Down Detector" "google.com is UP"
    ```

*Advantage:* The application remains 100% headless. It simply executes a standard binary, while the compositor's notification daemon (Mako, Dunst, SwayNC) handles the UI, animations, and history.

### Persistent Status Integration (Waybar)

For continuous visual status in a Wayland bar (like Waybar), the application writes a single-line JSON file to `/tmp/` (e.g., `/tmp/areyousad_status.json`). Waybar can natively consume this file to display a custom module indicating the overall system health.

This architecture ensures the binary remains tiny, consumes minimal RAM, starts instantaneously, and integrates seamlessly into the modern Linux desktop ecosystem.
