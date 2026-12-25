import os, pty, subprocess, select, time, termios, fcntl, struct, sys
master, slave = pty.openpty()
fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack('HHHH', (10 if sys.argv[2]=='wheel' else 12 if sys.argv[2]=='collapse' else 24), 80, 0, 0))
before = termios.tcgetattr(slave)
env = dict(os.environ, TERM='xterm-256color', SKILLS_MOUSE_HELPER='1', SKILLS_MOUSE_SCENARIO=sys.argv[2])
p = subprocess.Popen([sys.argv[1], '-test.run=^TestPromptMousePTY$'], stdin=slave, stdout=slave, stderr=slave, env=env)
data = b''
def until(marker):
 global data
 deadline = time.monotonic()+5
 while marker not in data:
  if time.monotonic()>deadline: raise AssertionError('missing '+repr(marker)+' in '+repr(data))
  if select.select([master], [], [], .1)[0]: data += os.read(master, 65536)
try:
 until(b'\x1b[6n')
 if sys.argv[2]=='timeout':
  until(b'\x1b[?1000l')
  os.write(master,b'j \r')
  until(b'RESULT:[beta]:<nil>')
 elif sys.argv[2]=='confirm-timeout':
  until(b'[y/N]: ')
  # Reporting stops as soon as the mouse is given up, not once answered.
  until(b'\x1b[?1000l')
  os.write(master,b'y\r'); until(b'RESULT:true:<nil>')
 elif sys.argv[2]=='stale':
  # The list is answered before its position reply arrives; that reply and
  # the one to its closing query must not place the confirmation's buttons.
  os.write(master,b'\r'); until(b'Overwrite?')
  while data.count(b'\x1b[6n')<3: data+=os.read(master,65536)
  os.write(master,b'\x1b[24;1R\x1b[24;1R\x1b[24;11R'); until(b'[ (y)es ]')
  os.write(master,b'\x1b[<0;3;24M'); time.sleep(.2)
  while select.select([master],[],[],.1)[0]: data+=os.read(master,65536)
  assert b'RESULT:' not in data, 'a click on the question answered it'
  os.write(master,b'\x1b[<0;12;24M'); until(b'RESULT:true:<nil>')
 elif sys.argv[2]=='confirm-resize':
  for n,cols in ((2,70),(3,60)):
   fcntl.ioctl(slave,termios.TIOCSWINSZ,struct.pack('HHHH',24,cols,0,0))
   while data.count(b'\x1b[6n')<n: data+=os.read(master,65536)
  # Only the reply to the last query says where the question now ends.
  os.write(master,b'\x1b[10;11R\x1b[11;1R\x1b[12;1R'); until(b'[ (y)es ]')
  os.write(master,b'\x1b[<0;14;11M\x1b[<0;14;12M'); until(b'RESULT:false:<nil>')
 elif sys.argv[2]=='confirm-release':
  os.write(master,b'\x1b[24;11R'); until(b'[ (y)es ]'); data=b''
  os.write(master,b'n\x1b[<0;12;24M'); until(b'\x1b[6n')
  os.write(master,b'\x1b[<0;12;24m\x1b[24;1R'); until(b'RESULT:true:<nil>')
  assert b'^[' not in data, 'the release leaked out of the prompt'
  assert b'n\x08 \x08yes' in data, 'typed text was left before the answer'
 elif sys.argv[2]=='confirm-wrap':
  # No room beside the question: the buttons move to the next row.
  os.write(master,b'\x1b[10;70R'); until(b'\r\n[ (y)es ]  [ (N)o ]: ')
  os.write(master,b'\x1b[<0;3;10M\x1b[<0;3;11M'); until(b'RESULT:true:<nil>')
 elif sys.argv[2].startswith('confirm-'):
  # The question ends at column 10, so Yes covers 12-20 and No 23-30.
  os.write(master,b'\x1b[24;11R'); until(b' [ (y)es ]  [ (N)o ]: ')
  assert b'[y/N]' not in data, 'the choices were shown twice'
  keys,want={
   'confirm-yes':(b'\x1b[<0;21;24M\x1b[<0;12;23M\x1b[<2;12;24M\x1b[<0;20;24M',b'true:<nil>'),
   'confirm-no':(b'y\x1b[<0;23;24M',b'false:<nil>'),
   'confirm-typed':(b'n\x7fyes\r',b'true:<nil>'),
   'confirm-other':('é\r'.encode(),b'false:<nil>'),
   'confirm-default':(b'\r',b'false:<nil>'),
   'confirm-interrupt':(b'\x03',b'false:interrupted'),
  }[sys.argv[2]]
  os.write(master,keys); until(b'RESULT:'+want)
 elif sys.argv[2]=='wheel': os.write(master,b'\x1b[10;1R')
 elif sys.argv[2]=='collapse': os.write(master,b'\x1b[12;1R')
 else: os.write(master, b'\x1b[24;1R')
 # A 23-line frame ends at row 24, hence beta is row 6.
 if sys.argv[2] in ('timeout','stale') or sys.argv[2].startswith('confirm-'): pass
 elif sys.argv[2]=='double':
  # Two rows in quick succession are two single clicks.
  os.write(master,b'\x1b[<0;10;5M\x1b[<0;10;5m\x1b[<0;10;6M\x1b[<0;10;6m')
  until('❯ beta'.encode()); time.sleep(.1)
  assert b'RESULT:' not in data, 'clicks on different rows committed'
  os.write(master,b'\x1b[<0;10;6M'); until(b'RESULT:beta:<nil>')
 elif sys.argv[2]=='slow':
  os.write(master,b'\x1b[<0;10;6M'); until('❯ beta'.encode()); time.sleep(.7)
  os.write(master,b'\x1b[<0;10;6M'); time.sleep(.2)
  while select.select([master],[],[],.1)[0]: data+=os.read(master,65536)
  assert b'RESULT:' not in data, 'slow clicks committed'
  os.write(master,b'\r'); until(b'RESULT:beta:<nil>')
 elif sys.argv[2]=='button':
  until(b'[ Confirm ]  [ Cancel ]')
  # The gap between the buttons and a right click do nothing.
  os.write(master,b'\x1b[<0;10;6M\x1b[<0;12;4M\x1b[<2;1;4M\x1b[<0;1;4M'); until(b'RESULT:beta:<nil>')
 elif sys.argv[2]=='cancel':
  os.write(master,b'\x1b[<0;14;4M'); until(b'RESULT::cancelled')
 elif sys.argv[2]=='repeat':
  # Double-clicking Confirm must not answer the prompt that follows.
  until(b'[ Confirm ]'); data=b''
  os.write(master,b'\x1b[<0;1;4M'); until(b'\x1b[6n')
  os.write(master,b'\x1b[24;1R'); until(b'Choose scope')
  while data.count(b'\x1b[6n')<2: data+=os.read(master,65536)
  os.write(master,b'\x1b[24;1R\x1b[<0;1;4M'); until(b'[ Confirm ]'); time.sleep(.7)
  while select.select([master],[],[],.1)[0]: data+=os.read(master,65536)
  assert b'RESULT:' not in data, 'one double-click answered two prompts'
  os.write(master,b'\x1b[<0;10;6M\x1b[<0;1;4M'); until(b'RESULT:[alpha]:<nil>:project:<nil>')
 elif sys.argv[2]=='collapse':
  os.write(master,b'\x1b[<0;7;8M'); until(b'child-00')
  data=b''; os.write(master,b'\x1b[<65;10;5M'); until(b'3 more above')
  # The focused fourth header is now at row 5. Collapsing must recenter
  # the five groups, so row 7 selects g2 and blank row 10 does nothing.
  os.write(master,b'\x1b[<0;7;5M\x1b[<0;10;7M\x1b[<0;10;10M\r')
  until(b'RESULT:[g2-skill]:<nil>')
 elif sys.argv[2]=='single':
  os.write(master,b'\x1b[<0;10;6M')
  until('❯ beta'.encode())
  assert b'RESULT:' not in data, 'click committed single selection'
  os.write(master,b'\r'); until(b'RESULT:beta:<nil>')
 elif sys.argv[2]=='wheel':
  os.write(master,b'\x1b[<65;10;5M \r')
  until(b'RESULT:[item-03]:<nil>')
 elif sys.argv[2]=='events':
  # Right/modifier/drag/release and non-list hits must never toggle.
  os.write(master,b'\x1b[<2;10;5M\x1b[<4;10;5M\x1b[<32;10;5M\x1b[<0;10;5m\x1b[<0;10;1M\x1b[<0;10;7M')
  os.write(master,b'\x1b[<0;'); time.sleep(.03); os.write(master,b'10;6M')
  # Multiple coalesced keyboard events survive the same read.
  os.write(master,b'\x1b[A \r'); until(b'RESULT:[alpha beta]:<nil>')
 elif sys.argv[2]=='escape':
  os.write(master,b'\x1b'); until(b'RESULT:[]:cancelled')
 elif sys.argv[2]=='tiny':
  os.write(master,b'\x1b[<0;10;6M'); until('[✓] beta'.encode())
  data=b''; fcntl.ioctl(slave,termios.TIOCSWINSZ,struct.pack('HHHH',5,15,0,0))
  until(b'Enlarge')
  os.write(master,b' \r'); time.sleep(.1)
  assert b'RESULT:' not in data, 'submitted invisible selection'
  data=b''; fcntl.ioctl(slave,termios.TIOCSWINSZ,struct.pack('HHHH',12,60,0,0))
  until(b'\x1b[6n'); os.write(master,b'\x1b[12;1R\r')
  until(b'RESULT:[beta]:<nil>')
 elif sys.argv[2] == 'group':
  # Disclosure at column 7 opens the group without selecting it.
  os.write(master,b'\x1b[<0;7;5M')
  until(b'master')
  # Selecting master covers child; clicking child cannot deselect the master.
  os.write(master,b'\x1b[<0;12;6M\x1b[<0;12;7M\r')
  until(b'RESULT:[master]:<nil>')
 elif sys.argv[2] == 'resize':
  os.write(master,b'\x1b[<0;10;6M')
  until('[✓] beta'.encode())
  data=b''
  fcntl.ioctl(slave,termios.TIOCSWINSZ,struct.pack('HHHH',12,60,0,0))
  until(b'\x1b[6n')
  # Old coordinates must not toggle alpha before the new anchor arrives.
  os.write(master,b'\x1b[<0;10;5M\x1b[12;1R\r')
  until(b'RESULT:[beta]:<nil>')
 else:
  os.write(master, b'\x1b[<0;10;6M\r')
  until(b'RESULT:[beta]:<nil>')
 p.wait(timeout=3)
 after = termios.tcgetattr(slave)
 # Darwin EXTPROC is kernel-owned/read-only in tcsetattr, not a raw mode flag.
 # https://github.com/apple-oss-distributions/xnu/blob/main/bsd/kern/tty.c
 if sys.platform == 'darwin':
  before[3] &= ~0x20000000; after[3] &= ~0x20000000
 assert before == after, 'terminal mode leaked'
 assert b'\x1b[?1000l' in data and b'\x1b[?1006l' in data, repr(data)
finally:
 if p.poll() is None: p.kill(); p.wait()
 os.close(master); os.close(slave)
