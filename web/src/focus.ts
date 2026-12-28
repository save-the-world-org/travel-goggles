import { useEffect, useRef } from 'react'

// useFocusOnMount focuses the element when its screen appears, so the touchpad's arrow keys and Enter start from
// it. The autofocus attribute only works on the first page load, not on the screens shown after it.
export function useFocusOnMount<T extends HTMLElement>(when = true) {
  const ref = useRef<T>(null)
  useEffect(() => {
    if (when) ref.current?.focus()
  }, [when])
  return ref
}
