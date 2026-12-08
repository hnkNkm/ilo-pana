// Tab panels take keyboard focus (bits-ui makes them tabbable), but the shadcn
// TabsContent primitive hides the outline. Every TabsContent we render adds this
// ring; it is inset so scroll containers do not clip it.
export const TAB_PANEL_FOCUS = 'focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring';
