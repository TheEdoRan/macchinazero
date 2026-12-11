-- Promote one story without ever changing its rank. Read the pin, rank
-- and page together so a concurrent vote can't shift the page boundary.
local p, feed = ARGV[1], ARGV[2]
local start, size = tonumber(ARGV[3]), tonumber(ARGV[4])
local key = p..feed
local call = redis.call
local pin = call('HGET',p..'pins',feed)
local rank = pin and call('ZRANK',key,pin)

-- Pages before the original position need one extra row from the
-- preceding page. Keep one lookahead row for the Next link.
local first = start
if rank and start > 0 and call('ZCARD',key) - 1 - rank >= start then
    first = start - 1
end
local ids = call('ZREVRANGE',key,first,start+size)
if rank then
    for i,member in ipairs(ids) do
        if member == pin then
            table.remove(ids,i)
            break
        end
    end
    if start == 0 then table.insert(ids,1,pin) end
end
-- The first value is the badge ID, separate from the page of stories.
table.insert(ids,1,rank and start == 0 and pin or 0)
return ids
