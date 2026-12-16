import { createContext, type ReactNode, useContext, useSyncExternalStore } from 'react';
import type { ChatState, ChatStore } from './chat';

const StoreContext = createContext<ChatStore | null>(null);

export function ChatProvider({ store, children }: { store: ChatStore; children: ReactNode }) {
  return <StoreContext.Provider value={store}>{children}</StoreContext.Provider>;
}

export function useStore(): ChatStore {
  const store = useContext(StoreContext);
  if (!store) throw new Error('ChatProvider missing');
  return store;
}

/** The current state; the component renders again when it changes. */
export function useChat(): [ChatState, ChatStore] {
  const store = useStore();
  const state = useSyncExternalStore(store.subscribe, store.getState);
  return [state, store];
}
