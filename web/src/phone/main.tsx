import { createRoot } from 'react-dom/client'
import { PhonePage } from './PhonePage'
import { newClient } from '../api/client'
import './phone.css'

createRoot(document.getElementById('root')!).render(<PhonePage client={newClient()} />)
